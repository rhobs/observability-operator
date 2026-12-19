package operator

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	olmv1alpha1 "github.com/operator-framework/api/pkg/operators/v1alpha1"
	"gotest.tools/v3/assert"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/apimachinery/pkg/util/yaml"
)

// Read the multi-document OLM overlay and the individual Perses and bundle files.
func readRoles(t *testing.T, files []string) map[string]rbacv1.ClusterRole {
	t.Helper()
	roles := map[string]rbacv1.ClusterRole{}
	for _, file := range files {
		data, err := os.ReadFile(file)
		assert.NilError(t, err)
		decoder := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(data), 4096)
		for {
			var role rbacv1.ClusterRole
			err := decoder.Decode(&role)
			if err == io.EOF {
				break
			}
			assert.NilError(t, err, file)
			assert.Equal(t, role.Kind, "ClusterRole", file)
			_, duplicate := roles[role.Name]
			assert.Assert(t, !duplicate && role.Name != "" && len(role.Rules) > 0, file)
			roles[role.Name] = role
		}
	}
	return roles
}

func TestBundledRoleInventory(t *testing.T) {
	files, err := filepath.Glob("../../deploy/perses/perses*_role.yaml")
	assert.NilError(t, err)
	want := readRoles(t, append(files, "../../deploy/olm/user-roles.yaml"))
	assert.Equal(t, len(want), 15) // Nine COO roles and six existing Perses roles.
	for _, bundle := range []string{"bundle", "bundle-art"} {
		t.Run(bundle, func(t *testing.T) {
			dir := filepath.Join("..", "..", bundle, "manifests")
			files, err := filepath.Glob(filepath.Join(dir, "*_clusterrole.yaml"))
			assert.NilError(t, err)
			roles := readRoles(t, files)
			assert.Equal(t, len(roles), len(want))
			for name, source := range want {
				role := roles[name]
				assert.Equal(t, role.Labels["observability.openshift.io/bundled-user-role"], "true", name)
				assert.Assert(t, role.AggregationRule == nil, name)
				for label := range role.Labels {
					assert.Assert(t, !strings.HasPrefix(label, "rbac.authorization.k8s.io/aggregate-to-"), name)
				}
				assert.DeepEqual(t, role.Rules, source.Rules)
			}

			files, err = filepath.Glob(filepath.Join(dir, "*.clusterserviceversion.yaml"))
			assert.NilError(t, err)
			assert.Equal(t, len(files), 1)
			data, err := os.ReadFile(files[0])
			assert.NilError(t, err)
			var csv olmv1alpha1.ClusterServiceVersion
			assert.NilError(t, yaml.Unmarshal(data, &csv))
			checkBundledGrants(t, roles, &csv)
		})
	}
}

func checkBundledGrants(t *testing.T, roles map[string]rbacv1.ClusterRole, csv *olmv1alpha1.ClusterServiceVersion) {
	t.Helper()
	// GlobalDatasource predates admission. Internal APIs use site-managed Roles.
	primary := sets.New("persesglobaldatasources.perses.dev")
	for _, rule := range protectedResources() {
		for _, resource := range rule.Resources {
			primary.Insert(resource + "." + rule.APIGroups[0])
		}
	}
	var internal []string
	assert.NilError(t, json.Unmarshal([]byte(csv.Annotations["operators.operatorframework.io/internal-objects"]), &internal))
	bundled := sets.New[string]()
	userDeletes := map[string][]string{}
	for name, role := range roles {
		for _, rule := range role.Rules {
			assert.Equal(t, len(rule.APIGroups), 1, name)
			group := rule.APIGroups[0]
			for _, resource := range rule.Resources {
				base, sub, _ := strings.Cut(resource, "/")
				if group != crAuthorizationGroup {
					bundled.Insert(base + "." + group)
				}
				assert.Assert(t, sub != "bearertokenfile" && resource != "*", name)
				if slices.Contains(rule.Verbs, "delete") || slices.Contains(rule.Verbs, "*") {
					userDeletes[name] = append(userDeletes[name], resource+"."+group)
				}
			}
		}
	}
	assert.DeepEqual(t, sets.List(bundled), sets.List(primary.Delete(internal...)))
	assert.DeepEqual(t, userDeletes, map[string][]string{
		"persesdashboard-editor-role":        {"persesdashboards.perses.dev", "persesdashboards." + crAuthorizationGroup},
		"persesdatasource-editor-role":       {"persesdatasources.perses.dev", "persesdatasources." + crAuthorizationGroup},
		"persesglobaldatasource-editor-role": {"persesglobaldatasources.perses.dev"},
	})

	// Only COO removes optional protected children and updates customized
	// ThanosQuerier monitors. It never needs the file grant.
	var deletes []string
	monitors := map[string][]string{}
	for _, p := range csv.Spec.InstallStrategy.StrategySpec.ClusterPermissions {
		for _, rule := range p.Rules {
			if !slices.Contains(rule.APIGroups, crAuthorizationGroup) && !slices.Contains(rule.APIGroups, "*") {
				continue
			}
			if slices.Contains(rule.Verbs, "delete") || slices.Contains(rule.Verbs, "*") {
				assert.Equal(t, p.ServiceAccountName, "observability-operator-sa")
				deletes = append(deletes, rule.Resources...)
			}
			for _, resource := range rule.Resources {
				if strings.HasPrefix(resource, "servicemonitors") || strings.HasPrefix(resource, "*") {
					assert.Equal(t, p.ServiceAccountName, "observability-operator-sa")
					assert.Equal(t, len(rule.ResourceNames), 0)
					monitors[resource] = append(monitors[resource], rule.Verbs...)
				}
			}
		}
	}
	slices.Sort(deletes)
	assert.DeepEqual(t, deletes, []string{"alertmanagers", "alertmanagers/crossnamespace", "perses", "persesdashboards", "persesdatasources"})
	assert.DeepEqual(t, monitors, map[string][]string{
		"servicemonitors":                {"create", "update"},
		"servicemonitors/crossnamespace": {"update"},
	})
}
