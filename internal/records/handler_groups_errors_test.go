package records_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/saintedlama/degubase/internal/testutil"
)

func TestListGroupsQueryParams(t *testing.T) {
	srv := testutil.NewServer(t)

	wb := testutil.MustReq(t, srv, "POST", "/api/workspaces/", map[string]any{"name": "groups"}, http.StatusCreated)
	wsCode := testutil.Field(t, testutil.Obj(t, wb), "code")
	tb := testutil.MustReq(t, srv, "POST", fmt.Sprintf("/api/workspaces/%s/tables/", wsCode), map[string]any{"name": "tasks"}, http.StatusCreated)
	tblCode := testutil.Field(t, testutil.Obj(t, tb), "code")
	base := fmt.Sprintf("/api/workspaces/%s/tables/%s", wsCode, tblCode)

	cb := testutil.MustReq(t, srv, "POST", base+"/columns/", map[string]any{"name": "status", "type": "text"}, http.StatusCreated)
	statusCode := testutil.Field(t, testutil.Obj(t, cb), "code")
	tc := testutil.MustReq(t, srv, "POST", base+"/columns/", map[string]any{"name": "title", "type": "text"}, http.StatusCreated)
	titleCode := testutil.Field(t, testutil.Obj(t, tc), "code")

	for _, row := range []map[string]any{
		{statusCode: "open", titleCode: "alpha"},
		{statusCode: "open", titleCode: "beta"},
		{statusCode: "done", titleCode: "gamma"},
	} {
		testutil.MustReq(t, srv, "POST", base+"/rows/", map[string]any{"data": row}, http.StatusCreated)
	}

	t.Run("filter shorthand, filters json, shorthand sort and search", func(t *testing.T) {
		query := url.Values{
			"groupBy":  {statusCode},
			"pageSize": {"10"},
			"filter":   {titleCode + ":contains:a"},
			"filters":  {fmt.Sprintf(`[{"col":%q,"op":"contains","value":"a"}]`, titleCode)},
			"sort":     {titleCode + ":desc"},
			"q":        {"a"},
		}
		testutil.MustReq(t, srv, "GET", base+"/groups?"+query.Encode(), nil, http.StatusOK)
	})

	t.Run("sort json array", func(t *testing.T) {
		query := url.Values{
			"groupBy": {statusCode},
			"sort":    {fmt.Sprintf(`[{"col":%q,"dir":"desc"}]`, titleCode)},
		}
		testutil.MustReq(t, srv, "GET", base+"/groups?"+query.Encode(), nil, http.StatusOK)
	})

	t.Run("missing groupBy", func(t *testing.T) {
		testutil.MustReq(t, srv, "GET", base+"/groups", nil, http.StatusBadRequest)
	})

	t.Run("invalid filters json", func(t *testing.T) {
		query := url.Values{"groupBy": {statusCode}, "filters": {"not-json"}}
		testutil.MustReq(t, srv, "GET", base+"/groups?"+query.Encode(), nil, http.StatusBadRequest)
	})

	t.Run("invalid filter shorthand", func(t *testing.T) {
		query := url.Values{"groupBy": {statusCode}, "filter": {"no-colon"}}
		testutil.MustReq(t, srv, "GET", base+"/groups?"+query.Encode(), nil, http.StatusBadRequest)
	})

	t.Run("invalid sort shorthand", func(t *testing.T) {
		query := url.Values{"groupBy": {statusCode}, "sort": {titleCode + ":sideways"}}
		testutil.MustReq(t, srv, "GET", base+"/groups?"+query.Encode(), nil, http.StatusBadRequest)
	})

	t.Run("invalid sort json", func(t *testing.T) {
		query := url.Values{"groupBy": {statusCode}, "sort": {"[broken"}}
		testutil.MustReq(t, srv, "GET", base+"/groups?"+query.Encode(), nil, http.StatusBadRequest)
	})

	t.Run("unknown group column", func(t *testing.T) {
		query := url.Values{"groupBy": {"does-not-exist"}}
		testutil.MustReq(t, srv, "GET", base+"/groups?"+query.Encode(), nil, http.StatusInternalServerError)
	})
}
