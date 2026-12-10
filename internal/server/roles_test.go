package server_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/server"
)

func TestConfigListsEachRolesPermissions(t *testing.T) {
	cfg := platformtest.LocalConfig()
	rec := do(server.Handler(cfg, server.Deps{}), "GET", "http://"+cfg.PublicURL.Host+"/v1/config", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body)
	}
	var body struct {
		Roles []struct {
			Name        string   `json:"name"`
			Permissions []string `json:"permissions"`
		} `json:"roles"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, role := range body.Roles {
		names = append(names, role.Name)
		var want []string
		for _, permission := range authz.PermissionsOf(authz.Role(role.Name)) {
			want = append(want, string(permission))
		}
		if len(want) == 0 || !slices.Equal(role.Permissions, want) {
			t.Errorf("the config says %s holds %v, want authz's %v", role.Name, role.Permissions, want)
		}
	}
	if want := []string{"viewer", "triager", "admin"}; !slices.Equal(names, want) {
		t.Errorf("the config lists the roles %v, want %v, the lowest first", names, want)
	}
}
