package b2b_test

import (
	"errors"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"go.uber.org/mock/gomock"
)

func textOf(r *mcp.CallToolResult) string {
	if r == nil || len(r.Content) == 0 {
		return ""
	}
	return r.Content[0].(mcp.TextContent).Text
}

const (
	chanB2BE = 1741970 // MSF-B2BE
	chanUK   = 1763063 // MSF-Demo-UK
)

func baseCompanyArgs(extra map[string]any) map[string]any {
	args := map[string]any{
		"company_name":     "Acme Corp",
		"company_email":    "info@acme.com",
		"company_phone":    "5555550100",
		"company_country":  "US",
		"admin_email":      "admin@acme.com",
		"admin_first_name": "Admin",
		"admin_last_name":  "User",
	}
	for k, v := range extra {
		args[k] = v
	}
	return args
}

func userOn(id int, email string, channelIDs ...int) *bigcommerce.B2BUser {
	u := &bigcommerce.B2BUser{ID: id, CompanyID: 42, Email: email, BCCustomerID: 1000 + id}
	for _, c := range channelIDs {
		u.ChannelList = append(u.ChannelList, bigcommerce.B2BUserChannel{ChannelID: c, ChannelName: "ch"})
	}
	return u
}

// --- guard: company create ---

func (s *B2BCompanyToolsSuite) TestCompanyCreateRequiresChannelIDsOnMultiStorefront() {
	s.expectMultiChannelStore()
	// No CreateB2BCompany expectation: the call must be rejected up front.
	res, err := s.callTool("b2b/companies/create", baseCompanyArgs(map[string]any{"confirmed": true}))
	s.NoError(err)
	s.True(res.IsError)
	msg := textOf(res)
	s.Contains(msg, "channel_ids is required")
	s.Contains(msg, "1741970")
	s.Contains(msg, "1763063")
}

func (s *B2BCompanyToolsSuite) TestCompanyCreateRejectsInternalChannelID() {
	s.expectMultiChannelStore()
	res, err := s.callTool("b2b/companies/create", baseCompanyArgs(map[string]any{
		"channel_ids": []any{float64(2933)}, // B2B's internal id for 1741970
	}))
	s.NoError(err)
	s.True(res.IsError)
	s.Contains(textOf(res), "internal channel id")
	s.Contains(textOf(res), "use 1741970")
}

func (s *B2BCompanyToolsSuite) TestCompanyCreateRejectsUnknownChannelID() {
	s.expectMultiChannelStore()
	res, err := s.callTool("b2b/companies/create", baseCompanyArgs(map[string]any{
		"channel_ids": []any{float64(999)},
	}))
	s.NoError(err)
	s.True(res.IsError)
	s.Contains(textOf(res), "not a B2B Edition storefront channel")
}

func (s *B2BCompanyToolsSuite) TestCompanyCreateRejectsUnknownOriginChannelID() {
	s.expectMultiChannelStore()
	res, err := s.callTool("b2b/companies/create", baseCompanyArgs(map[string]any{
		"channel_ids":       []any{float64(chanB2BE)},
		"origin_channel_id": float64(999),
	}))
	s.NoError(err)
	s.True(res.IsError)
	s.Contains(textOf(res), "origin_channel_id")
}

func (s *B2BCompanyToolsSuite) TestCompanyCreatePreviewWithValidChannelOnMultiStorefront() {
	s.expectMultiChannelStore()
	res, err := s.callTool("b2b/companies/create", baseCompanyArgs(map[string]any{
		"channel_ids":       []any{float64(chanB2BE)},
		"origin_channel_id": float64(chanB2BE),
	}))
	s.NoError(err)
	s.False(res.IsError)
	s.Equal("preview", s.parseJSON(res)["status"])
}

func (s *B2BCompanyToolsSuite) TestChannelGuardFailsOpenWhenChannelListUnavailable() {
	s.mockBC.EXPECT().ListB2BChannels(gomock.Any()).Return(nil, errors.New("boom")).AnyTimes()
	res, err := s.callTool("b2b/companies/create", baseCompanyArgs(nil))
	s.NoError(err)
	s.False(res.IsError)
	s.Equal("preview", s.parseJSON(res)["status"])
}

func (s *B2BCompanyToolsSuite) TestCompanyCreateConfirmedReportsChannelMismatch() {
	s.expectMultiChannelStore()
	co := sampleCompany()
	s.mockBC.EXPECT().CreateB2BCompany(gomock.Any(), gomock.Any()).Return(&co, nil)
	full := sampleCompany()
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&full, nil)
	// B2B Edition ignored the request and put the admin on the UK storefront.
	s.mockBC.EXPECT().ListB2BUsers(gomock.Any(), "companyId=42").
		Return([]bigcommerce.B2BUser{*userOn(1, "admin@acme.com", chanUK)}, nil)

	res, err := s.callTool("b2b/companies/create", baseCompanyArgs(map[string]any{
		"channel_ids": []any{float64(chanB2BE)},
		"confirmed":   true,
	}))
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("created", data["status"])
	s.Contains(data["channel_warning"], "users/update")
	s.Len(data["channel_mismatches"], 1)
}

func (s *B2BCompanyToolsSuite) TestCompanyCreateConfirmedNoWarningWhenChannelsMatch() {
	s.expectMultiChannelStore()
	co := sampleCompany()
	s.mockBC.EXPECT().CreateB2BCompany(gomock.Any(), gomock.Any()).Return(&co, nil)
	full := sampleCompany()
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&full, nil)
	s.mockBC.EXPECT().ListB2BUsers(gomock.Any(), "companyId=42").
		Return([]bigcommerce.B2BUser{*userOn(1, "admin@acme.com", chanB2BE)}, nil)

	res, err := s.callTool("b2b/companies/create", baseCompanyArgs(map[string]any{
		"channel_ids": []any{float64(chanB2BE)},
		"confirmed":   true,
	}))
	s.NoError(err)
	data := s.parseJSON(res)
	s.NotContains(data, "channel_warning")
	s.Len(data["storefronts"], 1)
}

// --- guard: bulk creates and user create ---

func (s *B2BCompanyToolsSuite) TestCompanyBulkCreateRequiresChannelIDsOnMultiStorefront() {
	s.expectMultiChannelStore()
	res, err := s.callTool("b2b/companies/bulk_create", map[string]any{
		"companies_json": `[{"company_name":"A","company_email":"a@a.com","company_phone":"1","company_country":"US","admin_email":"x@a.com","admin_first_name":"X","admin_last_name":"Y"}]`,
		"confirmed":      true,
	})
	s.NoError(err)
	s.True(res.IsError)
	s.Contains(textOf(res), "companies_json[0]")
	s.Contains(textOf(res), "channel_ids is required")
}

func (s *B2BCompanyToolsSuite) TestUserCreateRequiresChannelIDsOnMultiStorefront() {
	s.expectMultiChannelStore()
	res, err := s.callTool("b2b/companies/users/create", map[string]any{
		"company_id": float64(42), "email": "b@acme.com", "first_name": "B", "last_name": "C", "role": float64(1),
		"confirmed": true,
	})
	s.NoError(err)
	s.True(res.IsError)
	s.Contains(textOf(res), "channel_ids is required")
}

func (s *B2BCompanyToolsSuite) TestUserBulkCreateRequiresChannelIDsOnMultiStorefront() {
	s.expectMultiChannelStore()
	res, err := s.callTool("b2b/companies/users/bulk_create", map[string]any{
		"users_json": `[{"company_id":42,"email":"b@acme.com","first_name":"B","last_name":"C","role":1}]`,
		"confirmed":  true,
	})
	s.NoError(err)
	s.True(res.IsError)
	s.Contains(textOf(res), "users_json[0]")
}

// --- users/update channel_ids ---

func (s *B2BCompanyToolsSuite) TestUserUpdateChannelIDsPreviewShowsCurrent() {
	s.expectMultiChannelStore()
	s.mockBC.EXPECT().GetB2BUser(gomock.Any(), 7).Return(userOn(7, "u@acme.com", chanUK), nil)

	res, err := s.callTool("b2b/companies/users/update", map[string]any{
		"user_id": float64(7), "channel_ids": []any{float64(chanB2BE)},
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("preview", data["status"])
	s.Equal([]any{float64(chanUK)}, data["current_channel_ids"])
	s.Contains(data["message"], "REPLACES")
	patch := data["patch"].(map[string]any)
	s.Equal([]any{float64(chanB2BE)}, patch["channelIds"])
}

func (s *B2BCompanyToolsSuite) TestUserUpdateChannelIDsConfirmedVerifies() {
	s.expectMultiChannelStore()
	var sent bigcommerce.B2BUserUpdate
	s.mockBC.EXPECT().UpdateB2BUser(gomock.Any(), 7, gomock.Any()).
		DoAndReturn(func(_ any, _ int, p bigcommerce.B2BUserUpdate) (*bigcommerce.B2BUser, error) {
			sent = p
			return userOn(7, "u@acme.com"), nil // sparse PUT response
		})
	s.mockBC.EXPECT().GetB2BUser(gomock.Any(), 7).Return(userOn(7, "u@acme.com", chanB2BE), nil)

	res, err := s.callTool("b2b/companies/users/update", map[string]any{
		"user_id": float64(7), "channel_ids": []any{float64(chanB2BE)}, "confirmed": true,
	})
	s.NoError(err)
	s.False(res.IsError)
	s.Equal([]int{chanB2BE}, sent.ChannelIDs)
	data := s.parseJSON(res)
	s.Equal("updated", data["status"])
	s.NotContains(data, "channel_warning")
	user := data["user"].(map[string]any)
	s.Len(user["channels"], 1)
}

func (s *B2BCompanyToolsSuite) TestUserUpdateChannelIDsWarnsWhenNotApplied() {
	s.expectMultiChannelStore()
	s.mockBC.EXPECT().UpdateB2BUser(gomock.Any(), 7, gomock.Any()).Return(userOn(7, "u@acme.com"), nil)
	s.mockBC.EXPECT().GetB2BUser(gomock.Any(), 7).Return(userOn(7, "u@acme.com", chanUK), nil)

	res, err := s.callTool("b2b/companies/users/update", map[string]any{
		"user_id": float64(7), "channel_ids": []any{float64(chanB2BE)}, "confirmed": true,
	})
	s.NoError(err)
	s.False(res.IsError)
	s.Contains(s.parseJSON(res)["channel_warning"], "after the update")
}

func (s *B2BCompanyToolsSuite) TestUserUpdateRejectsEmptyChannelIDs() {
	res, err := s.callTool("b2b/companies/users/update", map[string]any{
		"user_id": float64(7), "channel_ids": []any{},
	})
	s.NoError(err)
	s.True(res.IsError)
	s.Contains(textOf(res), "at least one channelId")
}

func (s *B2BCompanyToolsSuite) TestUserUpdateRejectsInternalChannelID() {
	s.expectMultiChannelStore()
	res, err := s.callTool("b2b/companies/users/update", map[string]any{
		"user_id": float64(7), "channel_ids": []any{float64(2933)},
	})
	s.NoError(err)
	s.True(res.IsError)
	s.Contains(textOf(res), "use 1741970")
}

func (s *B2BCompanyToolsSuite) TestUserUpdateWithoutChannelIDsDoesNotTouchChannels() {
	// Profile-only updates must not call ListB2BChannels at all (no expectation set).
	s.mockBC.EXPECT().UpdateB2BUser(gomock.Any(), 7, gomock.Any()).Return(userOn(7, "u@acme.com"), nil)
	res, err := s.callTool("b2b/companies/users/update", map[string]any{
		"user_id": float64(7), "first_name": "New", "confirmed": true,
	})
	s.NoError(err)
	s.False(res.IsError)
	s.NotContains(s.parseJSON(res), "channel_warning")
}

// --- reads surface B2B channels ---

func (s *B2BCompanyToolsSuite) TestCompanyGetReportsDerivedStorefronts() {
	co := sampleCompany()
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&co, nil)
	s.mockBC.EXPECT().ListB2BUsers(gomock.Any(), "companyId=42").Return([]bigcommerce.B2BUser{
		*userOn(1, "a@acme.com", chanB2BE),
		*userOn(2, "b@acme.com", chanUK),
		*userOn(3, "c@acme.com", chanUK),
	}, nil)

	res, err := s.callTool("b2b/companies/get", map[string]any{"company_id": float64(42)})
	s.NoError(err)
	company := s.parseJSON(res)["company"].(map[string]any)
	sf := company["storefronts"].([]any)
	s.Len(sf, 2)
	// sorted by channel id: 1741970 first, then 1763063
	first := sf[0].(map[string]any)
	s.Equal(float64(chanB2BE), first["channel_id"])
	s.Equal(float64(1), first["user_count"])
	s.Equal(float64(2), sf[1].(map[string]any)["user_count"])
	s.Contains(company["storefronts_note"], "users/update")
}

func (s *B2BCompanyToolsSuite) TestUserGetIncludesChannels() {
	s.mockBC.EXPECT().GetB2BUser(gomock.Any(), 7).Return(userOn(7, "u@acme.com", chanUK), nil)
	res, err := s.callTool("b2b/companies/users/get", map[string]any{"user_id": float64(7)})
	s.NoError(err)
	user := s.parseJSON(res)["user"].(map[string]any)
	chs := user["channels"].([]any)
	s.Len(chs, 1)
	s.Equal(float64(chanUK), chs[0].(map[string]any)["channel_id"])
}
