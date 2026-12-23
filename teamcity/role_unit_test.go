package teamcity

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"terraform-provider-teamcity/client"
)

func testRoleResource(t *testing.T, handler http.HandlerFunc) (*roleResource, tfsdk.State, roleResourceModel) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	c := client.NewClient(server.URL, "", "", "", 0)
	r := &roleResource{client: &c}
	var schema resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &schema)
	perms, d := types.SetValue(types.StringType, []attr.Value{types.StringValue("run_build")})
	if d.HasError() {
		t.Fatal(d)
	}
	return r, tfsdk.State{Schema: schema.Schema}, roleResourceModel{
		Id:          types.StringValue("TEST"),
		Name:        types.StringValue("Test"),
		Included:    types.SetNull(types.StringType),
		Permissions: perms,
	}
}

func TestRoleCreatePartialResponse(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, post, get      string
		wantError, wantState bool
	}{
		{"id only", `{"id":"TEST"}`, `{"id":"TEST","name":"Test","permissions":{"permission":[{"id":"run_build"}]}}`, false, true},
		{"missing id", `{"name":"Test"}`, "", true, false},
		{"blank id", `{"id":" "}`, "", true, false},
		{"missing permissions", `{"id":"TEST"}`, `{"id":"TEST","name":"Test"}`, true, true},
		{"missing after create", `{"id":"TEST"}`, "", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, state, model := testRoleResource(t, func(w http.ResponseWriter, req *http.Request) {
				switch req.Method + " " + req.URL.Path {
				case "POST /app/rest/roles":
					w.WriteHeader(http.StatusCreated)
					fmt.Fprint(w, tc.post)
				case "GET /app/rest/roles/id:TEST":
					if tc.get == "" {
						http.NotFound(w, req)
						return
					}
					fmt.Fprint(w, tc.get)
				default:
					t.Errorf("unexpected request %s %s", req.Method, req.URL)
					http.NotFound(w, req)
				}
			})
			plan := tfsdk.Plan{Schema: state.Schema}
			model.Id = types.StringUnknown()
			if d := plan.Set(ctx, model); d.HasError() {
				t.Fatal(d)
			}
			resp := resource.CreateResponse{State: state}
			r.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)
			if resp.Diagnostics.HasError() != tc.wantError {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
			if !tc.wantState {
				if !resp.State.Raw.IsNull() {
					t.Fatal("wrote role without an ID to state")
				}
				return
			}
			var got roleResourceModel
			if d := resp.State.Get(ctx, &got); d.HasError() {
				t.Fatal(d)
			}
			if got.Id.ValueString() != "TEST" || !got.Name.Equal(model.Name) || !got.Included.IsNull() || !got.Permissions.Equal(model.Permissions) {
				t.Fatalf("unexpected state: %+v", got)
			}
		})
	}
}

func TestRoleUpdateNoContent(t *testing.T) {
	ctx := context.Background()
	want := []string{
		"DELETE /app/rest/roles/id:TEST/included/OLD",
		"PUT /app/rest/roles/id:TEST/included/NEW",
		"DELETE /app/rest/roles/id:TEST/permissions/run_build",
		"PUT /app/rest/roles/id:TEST/permissions/view_project",
		"GET /app/rest/roles/id:TEST",
	}
	requests := make(chan string, len(want))
	r, state, model := testRoleResource(t, func(w http.ResponseWriter, req *http.Request) {
		select {
		case requests <- req.Method + " " + req.URL.Path:
		default:
			t.Errorf("extra request %s %s", req.Method, req.URL)
		}
		if req.Method == http.MethodGet {
			fmt.Fprint(w, `{"id":"TEST","name":"Test","included":{"role":[{"id":"NEW"}]},"permissions":{"permission":[{"id":"view_project"}]}}`)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	model.Included = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("OLD")})
	if d := state.Set(ctx, model); d.HasError() {
		t.Fatal(d)
	}
	plan := tfsdk.Plan{Schema: state.Schema}
	model.Included = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("NEW")})
	model.Permissions = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("view_project")})
	if d := plan.Set(ctx, model); d.HasError() {
		t.Fatal(d)
	}
	resp := resource.UpdateResponse{State: state}
	r.Update(ctx, resource.UpdateRequest{State: state, Plan: plan}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	for _, expected := range want {
		select {
		case got := <-requests:
			if got != expected {
				t.Fatalf("got %q, want %q", got, expected)
			}
		default:
			t.Fatalf("missing request %q", expected)
		}
	}
	if !resp.State.Raw.Equal(plan.Raw) {
		t.Fatalf("unexpected state: %v", resp.State.Raw)
	}
}

func TestRoleReadIncompleteResponse(t *testing.T) {
	ctx := context.Background()
	for _, body := range []string{
		`null`,
		`{"id":"TEST"}`,
		`{"id":"TEST","name":"Test"}`,
		`{"id":"TEST","name":"Test","permissions":{"permission":[{}]}}`,
		`{"id":"TEST","name":"Test","permissions":{"permission":[]},"included":{"role":[{}]}}`,
	} {
		t.Run(body, func(t *testing.T) {
			r, state, model := testRoleResource(t, func(w http.ResponseWriter, req *http.Request) {
				fmt.Fprint(w, body)
			})
			if d := state.Set(ctx, model); d.HasError() {
				t.Fatal(d)
			}
			resp := resource.ReadResponse{State: state}
			r.Read(ctx, resource.ReadRequest{State: state}, &resp)
			if !resp.Diagnostics.HasError() || !resp.State.Raw.Equal(state.Raw) {
				t.Fatalf("expected diagnostic and unchanged state, got %+v", resp)
			}
		})
	}
}

func TestRoleReadEmptyAndMissing(t *testing.T) {
	ctx := context.Background()
	r, state, model := testRoleResource(t, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/app/rest/roles/id:TEST" {
			fmt.Fprint(w, `{"id":"TEST","name":"Test","permissions":{"permission":[]}}`)
			return
		}
		http.NotFound(w, req)
	})
	if d := state.Set(ctx, model); d.HasError() {
		t.Fatal(d)
	}
	resp := resource.ReadResponse{State: state}
	r.Read(ctx, resource.ReadRequest{State: state}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	var got roleResourceModel
	if d := resp.State.Get(ctx, &got); d.HasError() {
		t.Fatal(d)
	}
	if got.Permissions.IsNull() || len(got.Permissions.Elements()) != 0 || !got.Included.IsNull() {
		t.Fatalf("unexpected collections: %+v", got)
	}

	model.Id = types.StringValue("DELETED")
	if d := state.Set(ctx, model); d.HasError() {
		t.Fatal(d)
	}
	resp = resource.ReadResponse{State: state}
	r.Read(ctx, resource.ReadRequest{State: state}, &resp)
	if resp.Diagnostics.HasError() || !resp.State.Raw.IsNull() {
		t.Fatalf("expected 404 to remove role, got %+v", resp)
	}
}
