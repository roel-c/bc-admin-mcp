package bigcommerce

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}
}

func TestArchiveAndUnarchivePostIDArray(t *testing.T) {
	for _, tc := range []struct {
		path string
		call func(*Client) error
	}{
		{"/v3/promotions/archive", func(c *Client) error { return c.ArchivePromotions(context.Background(), []int{11, 12}) }},
		{"/v3/promotions/unarchive", func(c *Client) error { return c.UnarchivePromotions(context.Background(), []int{11, 12}) }},
	} {
		t.Run(tc.path, func(t *testing.T) {
			c := newTestPromotionsClient(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
				require.Equal(t, http.MethodPost, req.Method)
				require.True(t, strings.HasSuffix(req.URL.Path, tc.path), req.URL.Path)
				b, _ := io.ReadAll(req.Body)
				require.JSONEq(t, `[11,12]`, string(b))
				return jsonResponse(204, ""), nil
			}))
			require.NoError(t, tc.call(c))
		})
	}
}

func TestArchiveRejectsBadIDsWithoutRequest(t *testing.T) {
	c := newTestPromotionsClient(t, roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("no request expected")
		return nil, nil
	}))
	require.Error(t, c.ArchivePromotions(context.Background(), nil))
	require.Error(t, c.UnarchivePromotions(context.Background(), []int{0}))
}

func TestGetLatestPromotionTask(t *testing.T) {
	t.Run("task", func(t *testing.T) {
		c := newTestPromotionsClient(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
			require.True(t, strings.HasSuffix(req.URL.Path, "/v3/promotions/latest-task"))
			return jsonResponse(200, `{"data":{"promotion_id":678,"status":"completed","import":{"codes_total":3,"codes_created":2,"codes_failed":1,
				"failure_details":[{"message":"Duplicate codes found","codes":["A"]}]},"created_at":"2026-09-07T09:12:04+00:00",
				"finished_at":"2026-09-07T09:18:41+00:00","failure_reason":null}}`), nil
		}))
		task, err := c.GetLatestPromotionTask(context.Background())
		require.NoError(t, err)
		require.NotNil(t, task)
		require.Equal(t, 678, task.PromotionID)
		require.Equal(t, 2, task.Import.CodesCreated)
		require.Equal(t, []string{"A"}, task.Import.FailureDetails[0].Codes)
		require.Nil(t, task.FailureReason)
	})
	t.Run("no task is 204", func(t *testing.T) {
		c := newTestPromotionsClient(t, roundTripFunc(func(*http.Request) (*http.Response, error) {
			return jsonResponse(204, ""), nil
		}))
		task, err := c.GetLatestPromotionTask(context.Background())
		require.NoError(t, err)
		require.Nil(t, task)
	})
}

func TestIsFeaturedQuery(t *testing.T) {
	yes := true
	require.Contains(t, buildPromotionListQuery(PromotionListParams{IsFeatured: &yes}), "is_featured=true")
	no := false
	require.Contains(t, buildPromotionListQuery(PromotionListParams{IsFeatured: &no}), "is_featured=false")
	require.NotContains(t, buildPromotionListQuery(PromotionListParams{}), "is_featured")
}

func TestCouponCodeListFilters(t *testing.T) {
	q := buildCouponCodeListQuery(CouponCodeListParams{Code: "SAVE 10", ValidFromMin: 100, ValidUntilMax: 200})
	require.Contains(t, q, "code=SAVE+10")
	require.Contains(t, q, "valid_from%3Amin=100")
	require.Contains(t, q, "valid_until%3Amax=200")
}

func TestFindAndDeleteCouponCodeByCode(t *testing.T) {
	var methods []string
	c := newTestPromotionsClient(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		methods = append(methods, req.Method)
		require.True(t, strings.HasSuffix(req.URL.Path, "/v3/promotions/codes"))
		require.Equal(t, "SAVE 10", req.URL.Query().Get("code"))
		if req.Method == http.MethodGet {
			return jsonResponse(200, `{"data":[{"id":5,"promotion_id":9,"code":"SAVE 10"}],"meta":{}}`), nil
		}
		return jsonResponse(204, ""), nil
	}))
	codes, err := c.FindCouponCodes(context.Background(), "SAVE 10")
	require.NoError(t, err)
	require.Len(t, codes, 1)
	require.Equal(t, 9, codes[0].PromotionID)
	require.NoError(t, c.DeleteCouponCodeByCode(context.Background(), "SAVE 10"))
	require.Equal(t, []string{http.MethodGet, http.MethodDelete}, methods)
}

func TestRescheduleCouponCodesSendsNullToClear(t *testing.T) {
	var bodies []string
	c := newTestPromotionsClient(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		require.Equal(t, http.MethodPut, req.Method)
		require.True(t, strings.HasSuffix(req.URL.Path, "/v3/promotions/9/reschedulecodes"))
		b, _ := io.ReadAll(req.Body)
		bodies = append(bodies, string(b))
		return jsonResponse(204, ""), nil
	}))
	until := "2026-09-30T23:59:59+00:00"
	require.NoError(t, c.RescheduleCouponCodes(context.Background(), 9, []int{1, 2},
		&CouponCodeSchedule{ValidFrom: "2026-09-01T00:00:00+00:00", ValidUntil: &until}))
	require.NoError(t, c.RescheduleCouponCodes(context.Background(), 9, []int{1}, nil))
	require.JSONEq(t, `{"ids":[1,2],"schedule":{"valid_from":"2026-09-01T00:00:00+00:00","valid_until":"2026-09-30T23:59:59+00:00"}}`, bodies[0])
	require.JSONEq(t, `{"ids":[1],"schedule":null}`, bodies[1])

	require.Error(t, c.RescheduleCouponCodes(context.Background(), 9, make([]int, 251), nil))
}

func TestImportCouponCodesSendsMultipartFile(t *testing.T) {
	csvBody := "code,max_uses,max_uses_per_customer,valid_from,valid_until\nSAVE10,1,1,,\n"
	c := newTestPromotionsClient(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		require.Equal(t, http.MethodPost, req.Method)
		require.True(t, strings.HasSuffix(req.URL.Path, "/v3/promotions/9/import-codes"))
		mediaType, params, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
		require.NoError(t, err)
		require.Equal(t, "multipart/form-data", mediaType)
		mr := multipart.NewReader(req.Body, params["boundary"])
		part, err := mr.NextPart()
		require.NoError(t, err)
		require.Equal(t, "importfile", part.FormName())
		require.Equal(t, "codes.csv", part.FileName())
		got, _ := io.ReadAll(part)
		require.Equal(t, csvBody, string(got))
		_, err = mr.NextPart()
		require.ErrorIs(t, err, io.EOF)
		return jsonResponse(200, `{"data":{"promotion_id":9,"status":"queued","import":{"codes_total":1,"codes_created":0,"codes_failed":0,"failure_details":[]},"created_at":"2026-09-07T09:12:04+00:00","finished_at":null,"failure_reason":null}}`), nil
	}))
	task, err := c.ImportCouponCodes(context.Background(), 9, "codes.csv", []byte(csvBody))
	require.NoError(t, err)
	require.Equal(t, "queued", task.Status)
	require.Equal(t, 1, task.Import.CodesTotal)
}

func TestImportCouponCodes422KeepsBody(t *testing.T) {
	body := `{"status":422,"title":"The import file has rows that cannot be imported.","errors":{"rows":[{"row":2,"messages":["bad code"]}],"errors_truncated":false}}`
	c := newTestPromotionsClient(t, roundTripFunc(func(*http.Request) (*http.Response, error) {
		return jsonResponse(422, body), nil
	}))
	_, err := c.ImportCouponCodes(context.Background(), 9, "codes.csv", []byte("x"))
	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, 422, apiErr.StatusCode)
	var parsed map[string]any
	require.NoError(t, json.Unmarshal(apiErr.Body, &parsed))
}

// Do must still send JSON after the request loop was split out of it.
func TestDoStillSendsJSONContentType(t *testing.T) {
	c := newTestPromotionsClient(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		require.Equal(t, "application/json", req.Header.Get("Content-Type"))
		b, _ := io.ReadAll(req.Body)
		require.JSONEq(t, `{"a":1}`, string(b))
		return jsonResponse(200, `{}`), nil
	}))
	_, err := c.Post(context.Background(), "x", map[string]int{"a": 1})
	require.NoError(t, err)
}

// /reschedulecodes (and some other V3 endpoints) send errors as an array of
// {status, title} objects; the message must not be dropped.
func TestAPIErrorReadsErrorArrayTitles(t *testing.T) {
	e := &APIError{StatusCode: 422, Method: "PUT", Path: "promotions/40/reschedulecodes",
		Body: []byte(`{"errors":[{"status":422,"title":"Coupon code ids do not exist or do not belong to this promotion: 999999999.","type":"https://developer.bigcommerce.com/api-docs/getting-started/api-status-codes"}]}`)}
	require.Contains(t, e.Error(), "Coupon code ids do not exist or do not belong to this promotion: 999999999.")
}

func TestPromotionDecodesIsArchived(t *testing.T) {
	var p Promotion
	require.NoError(t, json.Unmarshal([]byte(`{"id":1,"is_archived":true}`), &p))
	require.NotNil(t, p.IsArchived)
	require.True(t, *p.IsArchived)
}
