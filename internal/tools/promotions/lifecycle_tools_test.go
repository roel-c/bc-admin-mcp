package promotions_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/discovery"
	"github.com/roel-c/bc-admin-mcp/internal/tools/promotions"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"
)

type LifecycleSuite struct {
	suite.Suite
	ctrl     *gomock.Controller
	mockBC   *MockBigCommercePromotionsAPI
	registry *discovery.Registry
}

func TestLifecycleSuite(t *testing.T) {
	suite.Run(t, new(LifecycleSuite))
}

func (s *LifecycleSuite) SetupTest() {
	s.ctrl = gomock.NewController(s.T())
	s.mockBC = NewMockBigCommercePromotionsAPI(s.ctrl)
	s.registry = discovery.NewRegistry()
	s.registry.RegisterCategory("marketing", "marketing")
	s.registry.RegisterCategory("marketing/promotions", "promotions")
	promotions.NewPromotionLifecycle(s.mockBC, nil).RegisterTools(s.registry)
}

func (s *LifecycleSuite) TearDownTest() { s.ctrl.Finish() }

func (s *LifecycleSuite) call(path string, args map[string]any) *mcp.CallToolResult {
	def := s.registry.GetTool(path)
	s.Require().NotNil(def, "tool %s not registered", path)
	res, err := def.Handler(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Name: path, Arguments: args}})
	s.Require().NoError(err)
	return res
}

func (s *LifecycleSuite) parseJSON(res *mcp.CallToolResult) map[string]any {
	s.Require().False(res.IsError, "unexpected tool error: %s", textOf(res))
	var m map[string]any
	s.Require().NoError(json.Unmarshal([]byte(textOf(res)), &m))
	return m
}

func (s *LifecycleSuite) TestArchivePreviewFlagsCouponPromotions() {
	s.mockBC.EXPECT().GetPromotion(gomock.Any(), 11).
		Return(&bigcommerce.Promotion{ID: 11, Name: "Auto", RedemptionType: "AUTOMATIC", Status: "ENABLED"}, nil)
	s.mockBC.EXPECT().GetPromotion(gomock.Any(), 12).
		Return(&bigcommerce.Promotion{ID: 12, Name: "Codes", RedemptionType: "COUPON", CouponType: "BULK"}, nil)
	s.mockBC.EXPECT().GetPromotion(gomock.Any(), 13).Return(nil, errors.New("not found"))

	data := s.parseJSON(s.call("marketing/promotions/archive", map[string]any{
		"promotion_ids": []any{float64(11), float64(12), float64(13), float64(12)},
	}))
	s.Equal("preview", data["status"])
	s.Equal(float64(3), data["count"], "duplicate ids are collapsed")
	warnings := joinWarnings(data)
	s.Contains(warnings, "coupon promotions [12] will lose ALL their coupon codes")
	s.Contains(warnings, "promotions [13] could not be fetched")
	matched, _ := data["matched"].([]any)
	s.Len(matched, 3)
	s.Contains(matched[2].(map[string]any)["error"], "not found")
}

func (s *LifecycleSuite) TestArchiveConfirmSendsDedupedIDs() {
	s.mockBC.EXPECT().ArchivePromotions(gomock.Any(), []int{11, 12}).Return(nil)
	data := s.parseJSON(s.call("marketing/promotions/archive", map[string]any{
		"promotion_ids": []any{float64(11), float64(12), float64(11)},
		"confirmed":     true,
	}))
	s.Equal("archived", data["status"])
}

func (s *LifecycleSuite) TestArchiveRejectsTooManyIDs() {
	ids := make([]any, 41)
	for i := range ids {
		ids[i] = float64(i + 1)
	}
	res := s.call("marketing/promotions/archive", map[string]any{"promotion_ids": ids, "confirmed": true})
	s.True(res.IsError)
	s.Contains(textOf(res), "max of 40")
}

func (s *LifecycleSuite) TestArchiveSurfacesAPIError() {
	s.mockBC.EXPECT().ArchivePromotions(gomock.Any(), []int{11}).Return(errors.New("BigCommerce API returned status 422"))
	res := s.call("marketing/promotions/archive", map[string]any{"promotion_ids": []any{float64(11)}, "confirmed": true})
	s.True(res.IsError)
	s.Contains(textOf(res), "archive failed")
}

func (s *LifecycleSuite) TestUnarchivePreviewAndConfirm() {
	yes := true
	s.mockBC.EXPECT().GetPromotion(gomock.Any(), 11).
		Return(&bigcommerce.Promotion{ID: 11, RedemptionType: "AUTOMATIC", IsArchived: &yes}, nil)
	data := s.parseJSON(s.call("marketing/promotions/unarchive", map[string]any{"promotion_ids": []any{float64(11)}}))
	s.Equal("preview", data["status"])
	s.Contains(joinWarnings(data), "bottom of the priority list")
	s.NotContains(joinWarnings(data), "not archived")

	s.mockBC.EXPECT().UnarchivePromotions(gomock.Any(), []int{11}).Return(nil)
	data = s.parseJSON(s.call("marketing/promotions/unarchive", map[string]any{"promotion_ids": []any{float64(11)}, "confirmed": true}))
	s.Equal("unarchived", data["status"])
}

func (s *LifecycleSuite) TestArchivePreviewNotesAlreadyArchived() {
	yes := true
	s.mockBC.EXPECT().GetPromotion(gomock.Any(), 12).
		Return(&bigcommerce.Promotion{ID: 12, RedemptionType: "COUPON", CouponType: "BULK", IsArchived: &yes}, nil)
	data := s.parseJSON(s.call("marketing/promotions/archive", map[string]any{"promotion_ids": []any{float64(12)}}))
	w := joinWarnings(data)
	s.Contains(w, "promotions [12] are already archived")
	s.NotContains(w, "lose ALL", "an archived promotion has no codes left to lose")
	s.Equal(true, data["matched"].([]any)[0].(map[string]any)["is_archived"])
}

func (s *LifecycleSuite) TestLatestTask() {
	s.mockBC.EXPECT().GetLatestPromotionTask(gomock.Any()).Return(nil, nil)
	data := s.parseJSON(s.call("marketing/promotions/latest_task", map[string]any{}))
	s.Equal("none", data["status"])

	s.mockBC.EXPECT().GetLatestPromotionTask(gomock.Any()).Return(&bigcommerce.PromotionTask{
		PromotionID: 9, Status: "processing",
		Import: &bigcommerce.PromotionTaskImport{CodesTotal: 10, CodesCreated: 4},
	}, nil)
	data = s.parseJSON(s.call("marketing/promotions/latest_task", map[string]any{}))
	task := data["task"].(map[string]any)
	s.Equal("processing", task["status"])
	s.Equal(float64(4), task["import"].(map[string]any)["codes_created"])
}

func joinWarnings(data map[string]any) string {
	ws, _ := data["warnings"].([]any)
	parts := make([]string, 0, len(ws))
	for _, w := range ws {
		parts = append(parts, fmt.Sprint(w))
	}
	return strings.Join(parts, " | ")
}
