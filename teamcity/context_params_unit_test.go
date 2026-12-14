package teamcity

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"terraform-provider-teamcity/client"
	"terraform-provider-teamcity/models"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type fakeContextParamsServer struct {
	mu           sync.Mutex
	projectGone  bool
	configErr500 bool
	paramsGone   bool
	syncMode     string
	params       map[string]string
	putCalls     int
}

func (f *fakeContextParamsServer) start(t *testing.T, projectID string) (*contextParamsResource, resource.SchemaResponse) {
	t.Helper()
	configPath := "/app/rest/projects/id:" + projectID + "/versionedSettings/config"
	paramsPath := "/app/rest/projects/id:" + projectID + "/versionedSettings/contextParameters"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()

		if f.projectGone {
			w.WriteHeader(http.StatusNotFound)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == configPath:
			if f.configErr500 {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte("internal error"))
				return
			}
			_ = json.NewEncoder(w).Encode(models.VersionedSettingsJson{
				SynchronizationMode: f.syncMode,
			})
		case r.Method == http.MethodGet && r.URL.Path == paramsPath:
			if f.paramsGone {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			resp := client.ContextParams{Params: make([]models.Property, 0, len(f.params))}
			for k, v := range f.params {
				resp.Params = append(resp.Params, models.Property{Name: k, Value: v})
			}
			_ = json.NewEncoder(w).Encode(resp)
		case r.Method == http.MethodPut && r.URL.Path == paramsPath:
			f.putCalls++
			var body client.ContextParams
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("invalid PUT body: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			f.params = make(map[string]string, len(body.Params))
			for _, p := range body.Params {
				f.params[p.Name] = p.Value
			}
			_ = json.NewEncoder(w).Encode(body)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)

	c := client.NewClient(server.URL, "token", "", "", 0)
	r := &contextParamsResource{client: &c}
	var schemaResp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)
	return r, schemaResp
}

func makeContextParamsModel(t *testing.T, projectID string, params map[string]string) contextParamsResourceModel {
	t.Helper()
	m, diags := types.MapValueFrom(context.Background(), types.StringType, params)
	if diags.HasError() {
		t.Fatalf("failed creating map value: %v", diags)
	}
	return contextParamsResourceModel{
		Project: types.StringValue(projectID),
		Params:  m,
	}
}

func readContextParamsState(t *testing.T, state tfsdk.State) (string, map[string]string) {
	t.Helper()
	var got contextParamsResourceModel
	if diags := state.Get(context.Background(), &got); diags.HasError() {
		t.Fatalf("failed reading state: %v", diags)
	}
	var params map[string]string
	if diags := got.Params.ElementsAs(context.Background(), &params, false); diags.HasError() {
		t.Fatalf("failed extracting params map: %v", diags)
	}
	return got.Project.ValueString(), params
}

func TestContextParams_CRUDHappyPath(t *testing.T) {
	fake := &fakeContextParamsServer{syncMode: "enabled"}
	r, schemaResp := fake.start(t, "Proj1")

	// Create
	createPlan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := createPlan.Set(context.Background(), makeContextParamsModel(t, "Proj1", map[string]string{"a": "1", "b": "two"})); diags.HasError() {
		t.Fatalf("failed setting plan: %v", diags)
	}
	createResp := resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	r.Create(context.Background(), resource.CreateRequest{Plan: createPlan}, &createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatalf("unexpected Create diagnostics: %v", createResp.Diagnostics)
	}
	proj, got := readContextParamsState(t, createResp.State)
	if proj != "Proj1" || !reflect.DeepEqual(got, map[string]string{"a": "1", "b": "two"}) {
		t.Fatalf("Create state = (%q, %v), want (Proj1, map[a:1 b:two])", proj, got)
	}

	// Read
	readResp := resource.ReadResponse{State: createResp.State}
	r.Read(context.Background(), resource.ReadRequest{State: createResp.State}, &readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("unexpected Read diagnostics: %v", readResp.Diagnostics)
	}
	proj, got = readContextParamsState(t, readResp.State)
	if proj != "Proj1" || !reflect.DeepEqual(got, map[string]string{"a": "1", "b": "two"}) {
		t.Fatalf("Read state = (%q, %v), want (Proj1, map[a:1 b:two])", proj, got)
	}

	// Update to empty map {}
	updatePlan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := updatePlan.Set(context.Background(), makeContextParamsModel(t, "Proj1", map[string]string{})); diags.HasError() {
		t.Fatalf("failed setting update plan: %v", diags)
	}
	updateResp := resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	r.Update(context.Background(), resource.UpdateRequest{Plan: updatePlan}, &updateResp)
	if updateResp.Diagnostics.HasError() {
		t.Fatalf("unexpected Update diagnostics: %v", updateResp.Diagnostics)
	}
	proj, got = readContextParamsState(t, updateResp.State)
	if proj != "Proj1" || got == nil || len(got) != 0 {
		t.Fatalf("Update empty state = (%q, %#v), want (Proj1, non-nil empty map)", proj, got)
	}

	// Delete
	deleteResp := resource.DeleteResponse{State: updateResp.State}
	r.Delete(context.Background(), resource.DeleteRequest{State: updateResp.State}, &deleteResp)
	if deleteResp.Diagnostics.HasError() {
		t.Fatalf("unexpected Delete diagnostics: %v", deleteResp.Diagnostics)
	}
	if fake.putCalls != 3 {
		t.Fatalf("expected 3 PUT calls (Create, Update, Delete), got %d", fake.putCalls)
	}
}

func TestContextParamsCreate_RejectsWhenVersionedSettingsNotEnabled(t *testing.T) {
	for _, mode := range []string{"useParentProjectSettings", "disabled"} {
		t.Run("mode="+mode, func(t *testing.T) {
			fake := &fakeContextParamsServer{syncMode: mode}
			r, schemaResp := fake.start(t, "Proj1")

			plan := tfsdk.Plan{Schema: schemaResp.Schema}
			if diags := plan.Set(context.Background(), makeContextParamsModel(t, "Proj1", map[string]string{"a": "1"})); diags.HasError() {
				t.Fatalf("failed setting plan: %v", diags)
			}
			resp := resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}

			r.Create(context.Background(), resource.CreateRequest{Plan: plan}, &resp)

			if !resp.Diagnostics.HasError() {
				t.Fatalf("expected error diagnostic when synchronizationMode=%q, got none", mode)
			}
			if !strings.Contains(resp.Diagnostics.Errors()[0].Summary(), "Versioned settings are not enabled") {
				t.Fatalf("unexpected diagnostic summary: %q", resp.Diagnostics.Errors()[0].Summary())
			}
			if !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), mode) {
				t.Fatalf("expected detail to mention mode %q, got: %q", mode, resp.Diagnostics.Errors()[0].Detail())
			}
			if fake.putCalls != 0 {
				t.Fatalf("expected 0 PUT calls when rejected, got %d", fake.putCalls)
			}
		})
	}
}

func TestContextParamsCreate_RejectsWhenProjectNotFound(t *testing.T) {
	fake := &fakeContextParamsServer{projectGone: true}
	r, schemaResp := fake.start(t, "MissingProj")

	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := plan.Set(context.Background(), makeContextParamsModel(t, "MissingProj", map[string]string{"a": "1"})); diags.HasError() {
		t.Fatalf("failed setting plan: %v", diags)
	}
	resp := resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}

	r.Create(context.Background(), resource.CreateRequest{Plan: plan}, &resp)

	if !resp.Diagnostics.HasError() {
		t.Fatalf("expected error diagnostic when project is missing")
	}
	if !strings.Contains(resp.Diagnostics.Errors()[0].Summary(), "Project not found") {
		t.Fatalf("unexpected diagnostic summary: %q", resp.Diagnostics.Errors()[0].Summary())
	}
	if fake.putCalls != 0 {
		t.Fatalf("expected 0 PUT calls when project missing, got %d", fake.putCalls)
	}
}

func TestContextParamsUpdate_RejectsWhenVersionedSettingsDisabledOutOfBand(t *testing.T) {
	fake := &fakeContextParamsServer{syncMode: "disabled"}
	r, schemaResp := fake.start(t, "Proj1")

	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := plan.Set(context.Background(), makeContextParamsModel(t, "Proj1", map[string]string{"a": "2"})); diags.HasError() {
		t.Fatalf("failed setting plan: %v", diags)
	}
	resp := resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}

	r.Update(context.Background(), resource.UpdateRequest{Plan: plan}, &resp)

	if !resp.Diagnostics.HasError() {
		t.Fatalf("expected error diagnostic when versioned settings disabled out-of-band")
	}
	if !strings.Contains(resp.Diagnostics.Errors()[0].Summary(), "Versioned settings are not enabled") {
		t.Fatalf("unexpected diagnostic summary: %q", resp.Diagnostics.Errors()[0].Summary())
	}
	if fake.putCalls != 0 {
		t.Fatalf("expected 0 PUT calls when rejected, got %d", fake.putCalls)
	}
}

func TestContextParams_PropagatesVersionedSettingsErrors(t *testing.T) {
	fake := &fakeContextParamsServer{configErr500: true}
	r, schemaResp := fake.start(t, "Proj1")

	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := plan.Set(context.Background(), makeContextParamsModel(t, "Proj1", map[string]string{"a": "1"})); diags.HasError() {
		t.Fatalf("failed setting plan: %v", diags)
	}
	state := tfsdk.State{Schema: schemaResp.Schema}
	if diags := state.Set(context.Background(), makeContextParamsModel(t, "Proj1", map[string]string{"a": "1"})); diags.HasError() {
		t.Fatalf("failed setting state: %v", diags)
	}

	createResp := resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	r.Create(context.Background(), resource.CreateRequest{Plan: plan}, &createResp)
	if !createResp.Diagnostics.HasError() || !strings.Contains(createResp.Diagnostics.Errors()[0].Summary(), "Error reading versioned settings") {
		t.Fatalf("Create diagnostics = %v, want Error reading versioned settings", createResp.Diagnostics)
	}

	readResp := resource.ReadResponse{State: state}
	r.Read(context.Background(), resource.ReadRequest{State: state}, &readResp)
	if !readResp.Diagnostics.HasError() || !strings.Contains(readResp.Diagnostics.Errors()[0].Summary(), "Error reading versioned settings") {
		t.Fatalf("Read diagnostics = %v, want Error reading versioned settings", readResp.Diagnostics)
	}

	updateResp := resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	r.Update(context.Background(), resource.UpdateRequest{Plan: plan}, &updateResp)
	if !updateResp.Diagnostics.HasError() || !strings.Contains(updateResp.Diagnostics.Errors()[0].Summary(), "Error reading versioned settings") {
		t.Fatalf("Update diagnostics = %v, want Error reading versioned settings", updateResp.Diagnostics)
	}
	if fake.putCalls != 0 {
		t.Fatalf("expected 0 PUT calls on GetVersionedSettings 500, got %d", fake.putCalls)
	}
}

func TestContextParamsRead_RemovesResourceWhenDisabledOrMissing(t *testing.T) {
	cases := []struct {
		name string
		fake *fakeContextParamsServer
	}{
		{name: "project_deleted", fake: &fakeContextParamsServer{projectGone: true}},
		{name: "versioned_settings_disabled", fake: &fakeContextParamsServer{syncMode: "disabled", params: map[string]string{"a": "1"}}},
		{name: "versioned_settings_use_parent", fake: &fakeContextParamsServer{syncMode: "useParentProjectSettings"}},
		{name: "context_params_404_after_config_enabled", fake: &fakeContextParamsServer{syncMode: "enabled", paramsGone: true}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, schemaResp := tc.fake.start(t, "Proj1")

			state := tfsdk.State{Schema: schemaResp.Schema}
			if diags := state.Set(context.Background(), makeContextParamsModel(t, "Proj1", map[string]string{"a": "1"})); diags.HasError() {
				t.Fatalf("failed setting state: %v", diags)
			}
			resp := resource.ReadResponse{State: state}

			r.Read(context.Background(), resource.ReadRequest{State: state}, &resp)

			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
			if !resp.State.Raw.IsNull() {
				t.Fatalf("expected resource to be removed from state, got %v", resp.State.Raw)
			}
		})
	}
}

func TestContextParamsDelete_IdempotentWhenProjectMissing(t *testing.T) {
	fake := &fakeContextParamsServer{projectGone: true}
	r, schemaResp := fake.start(t, "GoneProj")

	state := tfsdk.State{Schema: schemaResp.Schema}
	if diags := state.Set(context.Background(), makeContextParamsModel(t, "GoneProj", map[string]string{"a": "1"})); diags.HasError() {
		t.Fatalf("failed setting state: %v", diags)
	}
	resp := resource.DeleteResponse{State: state}

	r.Delete(context.Background(), resource.DeleteRequest{State: state}, &resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("expected idempotent delete on 404, got diagnostics: %v", resp.Diagnostics)
	}
}
