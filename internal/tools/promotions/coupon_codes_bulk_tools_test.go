package promotions_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/discovery"
	"github.com/roel-c/bc-admin-mcp/internal/tools/promotions"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"
)

const importHeader = "code,max_uses,max_uses_per_customer,valid_from,valid_until"

type CouponCodesBulkSuite struct {
	suite.Suite
	ctrl      *gomock.Controller
	mockBC    *MockBigCommercePromotionsAPI
	registry  *discovery.Registry
	uploadDir string
}

func TestCouponCodesBulkSuite(t *testing.T) {
	suite.Run(t, new(CouponCodesBulkSuite))
}

func (s *CouponCodesBulkSuite) SetupTest() {
	s.ctrl = gomock.NewController(s.T())
	s.mockBC = NewMockBigCommercePromotionsAPI(s.ctrl)
	s.uploadDir = s.T().TempDir()
	s.registry = discovery.NewRegistry()
	s.registry.RegisterCategory("marketing", "marketing")
	s.registry.RegisterCategory("marketing/promotions", "promotions")
	s.registry.RegisterCategory("marketing/promotions/coupon", "coupon")
	s.registry.RegisterCategory("marketing/promotions/coupon/codes", "codes")
	promotions.NewCouponCodes(s.mockBC, s.uploadDir).RegisterTools(s.registry)
}

func (s *CouponCodesBulkSuite) TearDownTest() { s.ctrl.Finish() }

func (s *CouponCodesBulkSuite) call(path string, args map[string]any) *mcp.CallToolResult {
	def := s.registry.GetTool(path)
	s.Require().NotNil(def, "tool %s not registered", path)
	res, err := def.Handler(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Name: path, Arguments: args}})
	s.Require().NoError(err)
	return res
}

func (s *CouponCodesBulkSuite) parseJSON(res *mcp.CallToolResult) map[string]any {
	s.Require().False(res.IsError, "unexpected tool error: %s", textOf(res))
	var m map[string]any
	s.Require().NoError(json.Unmarshal([]byte(textOf(res)), &m))
	return m
}

func (s *CouponCodesBulkSuite) requireError(res *mcp.CallToolResult, substr ...string) {
	s.Require().True(res.IsError, "expected tool error, got: %s", textOf(res))
	for _, sub := range substr {
		s.Contains(textOf(res), sub)
	}
}

// bulkPromo is a BULK coupon promotion running through 2026.
func bulkPromo() *bigcommerce.Promotion {
	return &bigcommerce.Promotion{
		ID: 9, Name: "Bulk", RedemptionType: "COUPON", CouponType: "BULK",
		StartDate: "2026-01-01T00:00:00+00:00", EndDate: "2026-12-31T23:59:59+00:00",
	}
}

func (s *CouponCodesBulkSuite) expectParent(p *bigcommerce.Promotion) {
	s.mockBC.EXPECT().GetPromotion(gomock.Any(), p.ID).Return(p, nil)
}

// ---------------------------------------------------------------------------
// list filters
// ---------------------------------------------------------------------------

func (s *CouponCodesBulkSuite) TestListPassesCodeAndWindowFilters() {
	expected := bigcommerce.CouponCodeListParams{Code: "SAVE10", ValidFromMin: 1756684800, ValidUntilMax: 1759276800}
	s.mockBC.EXPECT().ListCouponCodes(gomock.Any(), 9, expected).
		Return(&bigcommerce.CouponCodeListResponse{}, nil)
	s.parseJSON(s.call("marketing/promotions/coupon/codes/list", map[string]any{
		"promotion_id":    float64(9),
		"code":            "SAVE10",
		"valid_from_min":  "2025-09-01T00:00:00Z",
		"valid_until_max": "1759276800",
	}))
}

func (s *CouponCodesBulkSuite) TestListRejectsBadTimeFilter() {
	s.requireError(s.call("marketing/promotions/coupon/codes/list", map[string]any{
		"promotion_id": float64(9), "valid_from_min": "next tuesday",
	}), "valid_from_min must be RFC3339")
}

// ---------------------------------------------------------------------------
// find / delete_by_code
// ---------------------------------------------------------------------------

func (s *CouponCodesBulkSuite) TestFind() {
	s.mockBC.EXPECT().FindCouponCodes(gomock.Any(), "SAVE10").
		Return([]bigcommerce.CouponCode{{ID: 5, PromotionID: 9, Code: "SAVE10"}}, nil)
	data := s.parseJSON(s.call("marketing/promotions/coupon/codes/find", map[string]any{"code": "SAVE10"}))
	s.Equal(true, data["found"])
	s.Equal(float64(9), data["matches"].([]any)[0].(map[string]any)["promotion_id"])

	s.mockBC.EXPECT().FindCouponCodes(gomock.Any(), "NOPE").Return(nil, nil)
	data = s.parseJSON(s.call("marketing/promotions/coupon/codes/find", map[string]any{"code": "NOPE"}))
	s.Equal(false, data["found"])
}

func (s *CouponCodesBulkSuite) TestFindRequiresCode() {
	s.requireError(s.call("marketing/promotions/coupon/codes/find", map[string]any{}), "code is required")
}

func (s *CouponCodesBulkSuite) TestDeleteByCodePreviewNotFound() {
	s.mockBC.EXPECT().FindCouponCodes(gomock.Any(), "NOPE").Return(nil, nil)
	data := s.parseJSON(s.call("marketing/promotions/coupon/codes/delete_by_code", map[string]any{"code": "NOPE"}))
	s.Equal("not_found", data["status"])
}

func (s *CouponCodesBulkSuite) TestDeleteByCodePreviewThenConfirm() {
	s.mockBC.EXPECT().FindCouponCodes(gomock.Any(), "SAVE10").
		Return([]bigcommerce.CouponCode{{ID: 5, PromotionID: 9, Code: "SAVE10"}}, nil)
	data := s.parseJSON(s.call("marketing/promotions/coupon/codes/delete_by_code", map[string]any{"code": "SAVE10"}))
	s.Equal("preview", data["status"])

	s.mockBC.EXPECT().DeleteCouponCodeByCode(gomock.Any(), "SAVE10").Return(nil)
	data = s.parseJSON(s.call("marketing/promotions/coupon/codes/delete_by_code", map[string]any{"code": "SAVE10", "confirmed": true}))
	s.Equal("deleted", data["status"])
}

// ---------------------------------------------------------------------------
// reschedule
// ---------------------------------------------------------------------------

func (s *CouponCodesBulkSuite) TestRescheduleNeedsExactlyOneMode() {
	for _, args := range []map[string]any{
		{"promotion_id": float64(9), "code_ids": []any{float64(1)}},
		{"promotion_id": float64(9), "code_ids": []any{float64(1)}, "clear_schedule": true,
			"schedule": map[string]any{"valid_from": "2026-02-01T00:00:00Z", "valid_until": "2026-03-01T00:00:00Z"}},
	} {
		s.requireError(s.call("marketing/promotions/coupon/codes/reschedule", args), "exactly one of schedule")
	}
}

func (s *CouponCodesBulkSuite) TestRescheduleRejectsTooManyIDs() {
	ids := make([]any, 251)
	for i := range ids {
		ids[i] = float64(i + 1)
	}
	s.requireError(s.call("marketing/promotions/coupon/codes/reschedule", map[string]any{
		"promotion_id": float64(9), "code_ids": ids, "clear_schedule": true,
	}), "max of 250")
}

func (s *CouponCodesBulkSuite) TestRescheduleRefusesSingleCouponPromotion() {
	p := bulkPromo()
	p.CouponType = "SINGLE"
	s.expectParent(p)
	s.requireError(s.call("marketing/promotions/coupon/codes/reschedule", map[string]any{
		"promotion_id": float64(9), "code_ids": []any{float64(1)}, "clear_schedule": true,
	}), "coupon_type=BULK")
}

func (s *CouponCodesBulkSuite) TestRescheduleChecksWindowAgainstPromotion() {
	cases := []struct {
		name  string
		sched map[string]any
		want  string
	}{
		{"before start", map[string]any{"valid_from": "2025-12-01T00:00:00Z", "valid_until": "2026-02-01T00:00:00Z"}, "before the promotion's start_date"},
		{"after end", map[string]any{"valid_from": "2026-02-01T00:00:00Z", "valid_until": "2027-02-01T00:00:00Z"}, "after the promotion's end_date"},
		{"open end on dated promotion", map[string]any{"valid_from": "2026-02-01T00:00:00Z", "valid_until": nil}, "valid_until is required"},
		{"until before from", map[string]any{"valid_from": "2026-03-01T00:00:00Z", "valid_until": "2026-02-01T00:00:00Z"}, "must be after valid_from"},
	}
	for _, tc := range cases {
		s.Run(tc.name, func() {
			s.expectParent(bulkPromo())
			s.requireError(s.call("marketing/promotions/coupon/codes/reschedule", map[string]any{
				"promotion_id": float64(9), "code_ids": []any{float64(1)}, "schedule": tc.sched,
			}), tc.want)
		})
	}
}

func (s *CouponCodesBulkSuite) TestRescheduleOpenEndAllowedWhenPromotionHasNoEnd() {
	p := bulkPromo()
	p.EndDate = ""
	s.expectParent(p)
	data := s.parseJSON(s.call("marketing/promotions/coupon/codes/reschedule", map[string]any{
		"promotion_id": float64(9), "code_ids": []any{float64(1)},
		"schedule": map[string]any{"valid_from": "2026-02-01T00:00:00Z", "valid_until": nil},
	}))
	s.Equal("preview", data["status"])
}

func (s *CouponCodesBulkSuite) TestRescheduleConfirmSetAndClear() {
	s.expectParent(bulkPromo())
	s.mockBC.EXPECT().RescheduleCouponCodes(gomock.Any(), 9, []int{1, 2}, gomock.Any()).
		DoAndReturn(func(_ context.Context, _ int, _ []int, sched *bigcommerce.CouponCodeSchedule) error {
			s.Require().NotNil(sched)
			s.Equal("2026-02-01T00:00:00Z", sched.ValidFrom)
			s.Equal("2026-03-01T00:00:00Z", *sched.ValidUntil)
			return nil
		})
	data := s.parseJSON(s.call("marketing/promotions/coupon/codes/reschedule", map[string]any{
		"promotion_id": float64(9), "code_ids": []any{float64(1), float64(2), float64(1)}, "confirmed": true,
		"schedule": map[string]any{"valid_from": "2026-02-01T00:00:00Z", "valid_until": "2026-03-01T00:00:00Z"},
	}))
	s.Equal("rescheduled", data["status"])

	s.expectParent(bulkPromo())
	s.mockBC.EXPECT().RescheduleCouponCodes(gomock.Any(), 9, []int{1}, (*bigcommerce.CouponCodeSchedule)(nil)).Return(nil)
	data = s.parseJSON(s.call("marketing/promotions/coupon/codes/reschedule", map[string]any{
		"promotion_id": float64(9), "code_ids": []any{float64(1)}, "clear_schedule": true, "confirmed": true,
	}))
	s.Equal("schedule_cleared", data["status"])
}

// ---------------------------------------------------------------------------
// import
// ---------------------------------------------------------------------------

func csvOf(rows ...string) string {
	return importHeader + "\n" + strings.Join(rows, "\n") + "\n"
}

func (s *CouponCodesBulkSuite) TestImportNeedsExactlyOneSource() {
	s.requireError(s.call("marketing/promotions/coupon/codes/import", map[string]any{"promotion_id": float64(9)}),
		"exactly one of csv")
	s.requireError(s.call("marketing/promotions/coupon/codes/import", map[string]any{
		"promotion_id": float64(9), "csv": csvOf("A,,,,"), "file_path": "a.csv",
	}), "exactly one of csv")
}

func (s *CouponCodesBulkSuite) TestImportRejectsWrongHeader() {
	s.expectParent(bulkPromo())
	s.requireError(s.call("marketing/promotions/coupon/codes/import", map[string]any{
		"promotion_id": float64(9), "csv": "code,uses\nA,1\n",
	}), "header line must be exactly")
}

func (s *CouponCodesBulkSuite) TestImportRefusesAutomaticParent() {
	s.expectParent(&bigcommerce.Promotion{ID: 9, RedemptionType: "AUTOMATIC"})
	s.requireError(s.call("marketing/promotions/coupon/codes/import", map[string]any{
		"promotion_id": float64(9), "csv": csvOf("A,,,,"),
	}), "AUTOMATIC")
}

func (s *CouponCodesBulkSuite) TestImportReportsBadRowsByLine() {
	s.expectParent(bulkPromo())
	res := s.call("marketing/promotions/coupon/codes/import", map[string]any{
		"promotion_id": float64(9),
		"csv": csvOf(
			"GOOD1,1,1,,",                   // line 2: ok
			"bad!code,1,1,,",                // line 3: charset
			"GOOD2,-1,x,,",                  // line 4: both limits
			"GOOD3,,,,2026-03-01T00:00:00Z", // line 5: until without from
			"GOOD4,1",                       // line 6: column count
			"GOOD5,,,2026-02-01T00:00:00Z,", // line 7: dated promotion needs until
			"GOOD6,,,2025-02-01T00:00:00Z,2026-03-01T00:00:00Z", // line 8: before start
			"0,,,,", // line 9: code 0
		),
	})
	s.requireError(res, "nothing was uploaded")
	text := textOf(res)
	for _, row := range []int{3, 4, 5, 6, 7, 8, 9} {
		s.Contains(text, fmt.Sprintf(`"row":%d`, row))
	}
	s.NotContains(text, `"row":2`)
	s.Contains(text, "max_uses must be a whole number")
	s.Contains(text, "max_uses_per_customer must be a whole number")
	s.Contains(text, "valid_from is required when valid_until is set")
	s.Contains(text, "Expected 5 columns, found 2")
	s.Contains(text, "before the promotion's start_date")
}

func (s *CouponCodesBulkSuite) TestImportCapsReportedErrorsAt20() {
	s.expectParent(bulkPromo())
	rows := make([]string, 25)
	for i := range rows {
		rows[i] = "bad!,,,,"
	}
	res := s.call("marketing/promotions/coupon/codes/import", map[string]any{"promotion_id": float64(9), "csv": csvOf(rows...)})
	s.requireError(res, `"errors_truncated":true`)
	s.Equal(20, strings.Count(textOf(res), `"row":`))
}

func (s *CouponCodesBulkSuite) TestImportPreviewFlagsDuplicatesAndSkipsBlankLines() {
	s.expectParent(bulkPromo())
	data := s.parseJSON(s.call("marketing/promotions/coupon/codes/import", map[string]any{
		"promotion_id": float64(9),
		"csv":          "\xEF\xBB\xBF" + csvOf("SAVE1,1,1,,", "", "save1,1,1,,", "SAVE2,0,0,2026-02-01T00:00:00Z,2026-03-01T00:00:00Z"),
	}))
	s.Equal("preview", data["status"])
	s.Equal(float64(3), data["rows"])
	s.Equal([]any{"SAVE1", "SAVE2"}, data["sample_codes"])
	s.Equal("coupon-codes.csv", data["file_name"])
	s.Contains(data["warnings"].([]any)[0], "1 code(s) repeat an earlier row")
}

func (s *CouponCodesBulkSuite) TestImportConfirmUploadsWithoutBOM() {
	s.expectParent(bulkPromo())
	body := csvOf("SAVE1,1,1,,")
	s.mockBC.EXPECT().ImportCouponCodes(gomock.Any(), 9, "spring.csv", []byte(body)).
		Return(&bigcommerce.PromotionTask{PromotionID: 9, Status: "queued"}, nil)
	data := s.parseJSON(s.call("marketing/promotions/coupon/codes/import", map[string]any{
		"promotion_id": float64(9), "csv": "\xEF\xBB\xBF" + body, "file_name": "spring.csv", "confirmed": true,
	}))
	s.Equal("import_started", data["status"])
	s.Equal("queued", data["task"].(map[string]any)["status"])
}

func (s *CouponCodesBulkSuite) TestImportRejectsNonCSVFileName() {
	s.requireError(s.call("marketing/promotions/coupon/codes/import", map[string]any{
		"promotion_id": float64(9), "csv": csvOf("A,,,,"), "file_name": "codes.txt",
	}), "must end in .csv")
}

func (s *CouponCodesBulkSuite) TestImportFromUploadDir() {
	body := csvOf("SAVE1,1,1,,")
	s.Require().NoError(os.MkdirAll(filepath.Join(s.uploadDir, "codes"), 0o755))
	s.Require().NoError(os.WriteFile(filepath.Join(s.uploadDir, "codes", "spring.csv"), []byte(body), 0o600))

	s.expectParent(bulkPromo())
	s.mockBC.EXPECT().ImportCouponCodes(gomock.Any(), 9, "spring.csv", []byte(body)).
		Return(&bigcommerce.PromotionTask{PromotionID: 9, Status: "queued"}, nil)
	data := s.parseJSON(s.call("marketing/promotions/coupon/codes/import", map[string]any{
		"promotion_id": float64(9), "file_path": "codes/spring.csv", "confirmed": true,
	}))
	s.Equal("import_started", data["status"])
}

func (s *CouponCodesBulkSuite) TestImportFilePathStaysInUploadDir() {
	s.requireError(s.call("marketing/promotions/coupon/codes/import", map[string]any{
		"promotion_id": float64(9), "file_path": "../outside.csv",
	}), "within the configured upload directory")
	s.requireError(s.call("marketing/promotions/coupon/codes/import", map[string]any{
		"promotion_id": float64(9), "file_path": "/etc/codes.csv",
	}), "relative to the configured upload directory")
}

func (s *CouponCodesBulkSuite) TestImportFilePathDisabledWithoutUploadDir() {
	reg := discovery.NewRegistry()
	reg.RegisterCategory("marketing", "m")
	reg.RegisterCategory("marketing/promotions", "p")
	reg.RegisterCategory("marketing/promotions/coupon", "c")
	reg.RegisterCategory("marketing/promotions/coupon/codes", "codes")
	promotions.NewCouponCodes(s.mockBC, "").RegisterTools(reg)
	res, err := reg.GetTool("marketing/promotions/coupon/codes/import").Handler(context.Background(),
		mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: map[string]any{"promotion_id": float64(9), "file_path": "a.csv"}}})
	s.Require().NoError(err)
	s.requireError(res, "BC_UPLOAD_DIR")
}

func (s *CouponCodesBulkSuite) TestImportMapsBigCommerceRowErrors() {
	s.expectParent(bulkPromo())
	s.mockBC.EXPECT().ImportCouponCodes(gomock.Any(), 9, gomock.Any(), gomock.Any()).Return(nil,
		fmt.Errorf("import coupon codes into promotion 9: %w", &bigcommerce.APIError{
			StatusCode: 422,
			Body:       []byte(`{"status":422,"title":"The import file has rows that cannot be imported.","errors":{"rows":[{"row":2,"messages":["server says no"]}],"errors_truncated":false}}`),
		}))
	s.requireError(s.call("marketing/promotions/coupon/codes/import", map[string]any{
		"promotion_id": float64(9), "csv": csvOf("SAVE1,1,1,,"), "confirmed": true,
	}), "no codes were created", "server says no")
}

func (s *CouponCodesBulkSuite) TestImportMapsConcurrentImport429() {
	s.expectParent(bulkPromo())
	s.mockBC.EXPECT().ImportCouponCodes(gomock.Any(), 9, gomock.Any(), gomock.Any()).
		Return(nil, fmt.Errorf("max retries (3) exceeded: rate limited (429)"))
	s.requireError(s.call("marketing/promotions/coupon/codes/import", map[string]any{
		"promotion_id": float64(9), "csv": csvOf("SAVE1,1,1,,"), "confirmed": true,
	}), "another coupon code import is probably still running", "latest_task")
}

// generate_bulk now checks its schedule against the parent's dates too.
func (s *CouponCodesBulkSuite) TestGenerateBulkChecksScheduleWindow() {
	s.expectParent(bulkPromo())
	s.requireError(s.call("marketing/promotions/coupon/codes/generate_bulk", map[string]any{
		"promotion_id": float64(9), "batch_size": float64(5),
		"schedule": map[string]any{"valid_from": "2027-01-01T00:00:00Z", "valid_until": "2027-02-01T00:00:00Z"},
	}), "after the promotion's end_date")
}

func (s *CouponCodesBulkSuite) TestBulkOpsRefuseArchivedParent() {
	yes := true
	archived := bulkPromo()
	archived.IsArchived = &yes
	for _, tc := range []struct {
		path string
		args map[string]any
	}{
		{"marketing/promotions/coupon/codes/reschedule", map[string]any{"promotion_id": float64(9), "code_ids": []any{float64(1)}, "clear_schedule": true}},
		{"marketing/promotions/coupon/codes/import", map[string]any{"promotion_id": float64(9), "csv": csvOf("A,,,,")}},
		{"marketing/promotions/coupon/codes/generate_bulk", map[string]any{"promotion_id": float64(9), "batch_size": float64(1)}},
	} {
		s.Run(tc.path, func() {
			s.expectParent(archived)
			s.requireError(s.call(tc.path, tc.args), "is archived", "unarchive")
		})
	}
}
