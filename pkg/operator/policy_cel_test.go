package operator

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/cel-go/cel"
	"gotest.tools/v3/assert"
	admissionv1 "k8s.io/api/admission/v1"
	registration "k8s.io/api/admissionregistration/v1"
	authenticationv1 "k8s.io/api/authentication/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/version"
	"k8s.io/apiserver/pkg/admission"
	plugincel "k8s.io/apiserver/pkg/admission/plugin/cel"
	"k8s.io/apiserver/pkg/admission/plugin/webhook/predicates/rules"
	celconfig "k8s.io/apiserver/pkg/apis/cel"
	"k8s.io/apiserver/pkg/authentication/user"
	"k8s.io/apiserver/pkg/authorization/authorizer"
	"k8s.io/apiserver/pkg/cel/environment"
	webhook "sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

type policyExpression struct {
	name, expression string
	result           *cel.Type
}

func (e policyExpression) GetName() string          { return e.name }
func (e policyExpression) GetExpression() string    { return e.expression }
func (e policyExpression) ReturnTypes() []*cel.Type { return []*cel.Type{e.result} }

// Exercise the API server's rule matcher, CEL compiler and lazy variables.
// Evaluation errors must fail the test even when a denial is expected.
func compileTestDenial(t *testing.T, policy *registration.ValidatingAdmissionPolicy) func(*testing.T, admissionv1.AdmissionRequest, authorizer.UnconditionalAuthorizer) string {
	t.Helper()
	compiler, err := plugincel.NewCompositedCompiler(environment.MustBaseEnvSet(version.MajorMinor(1, 30)))
	assert.NilError(t, err)
	opts := plugincel.OptionalVariableDeclarations{HasAuthorizer: true}
	for _, v := range policy.Spec.Variables {
		result := compiler.CompileAndStoreVariable(policyExpression{v.Name, v.Expression, cel.AnyType}, opts, environment.NewExpressions)
		if result.Error != nil {
			t.Fatal(result.Error)
		}
	}
	var validations, messages []plugincel.ExpressionAccessor
	for _, v := range policy.Spec.Validations {
		validations = append(validations, policyExpression{"", v.Expression, cel.BoolType})
		message := v.MessageExpression
		if message == "" {
			message = strconv.Quote(v.Message)
		}
		messages = append(messages, policyExpression{"", message, cel.StringType})
	}
	evaluator := compiler.CompileCondition(validations, opts, environment.NewExpressions)
	// The API server evaluates messageExpression without an authorizer.
	messageEvaluator := compiler.CompileCondition(messages, plugincel.OptionalVariableDeclarations{}, environment.NewExpressions)
	for _, err := range append(evaluator.CompilationErrors(), messageEvaluator.CompilationErrors()...) {
		t.Fatal(err)
	}
	return func(t *testing.T, req admissionv1.AdmissionRequest, authz authorizer.UnconditionalAuthorizer) string {
		t.Helper()
		attr := admission.NewAttributesRecord(nil, nil, schema.GroupVersionKind(req.Kind), req.Namespace, req.Name,
			schema.GroupVersionResource(req.Resource), req.SubResource, admission.Operation(req.Operation), nil, false,
			&user.DefaultInfo{Name: req.UserInfo.Username, Groups: req.UserInfo.Groups})
		if !slices.ContainsFunc(policy.Spec.MatchConstraints.ResourceRules, func(rule registration.NamedRuleWithOperations) bool {
			return (&rules.Matcher{Rule: rule.RuleWithOperations, Attr: attr}).Matches()
		}) {
			return ""
		}
		object := func(raw runtime.RawExtension) runtime.Object {
			if len(raw.Raw) == 0 {
				return raw.Object
			}
			obj := &unstructured.Unstructured{}
			assert.NilError(t, json.Unmarshal(raw.Raw, &obj.Object))
			return obj
		}
		versioned := &admission.VersionedAttributes{
			Attributes:         attr,
			VersionedObject:    admission.NewLazyObject(object(req.Object)),
			VersionedOldObject: admission.NewLazyObject(object(req.OldObject)),
		}
		results, remaining, err := evaluator.ForInput(t.Context(), versioned, &req, plugincel.OptionalVariableBindings{Authorizer: authz}, nil, celconfig.RuntimeCELCostBudget)
		assert.NilError(t, err)
		texts, _, err := messageEvaluator.ForInput(t.Context(), versioned, &req, plugincel.OptionalVariableBindings{}, nil, remaining)
		assert.NilError(t, err)
		var denial string
		for i, result := range results {
			assert.NilError(t, result.Error)
			assert.NilError(t, texts[i].Error)
			if result.EvalResult.Value() != true && denial == "" {
				denial = texts[i].EvalResult.Value().(string)
				assert.Assert(t, denial != "" && !strings.Contains(denial, "\n"))
			}
		}
		return denial
	}
}

// Use the same grants for the CEL authorizer and the webhook's SubjectAccessReviews.
func (c *reviewClient) Authorize(_ context.Context, a authorizer.Attributes) (authorizer.Decision, string, error) {
	if slices.Contains(c.grants, authorizationv1.ResourceAttributes{
		Group: a.GetAPIGroup(), Resource: a.GetResource(), Subresource: a.GetSubresource(),
		Namespace: a.GetNamespace(), Name: a.GetName(), Verb: a.GetVerb(),
	}) {
		return authorizer.DecisionAllow, "", nil
	}
	return authorizer.DecisionDeny, "", nil
}

func TestWriteScopes(t *testing.T) {
	denial := compileTestDenial(t, newAuthorizationPolicy(metav1.OwnerReference{}))
	c := &reviewClient{}
	hook, err := newCRWriteAuthorizer(c)
	assert.NilError(t, err)
	const (
		local    = `{"spec":{}}`
		selected = `{"spec":{"namespaceSelector":{},"createClusterRoleBindings":"NoClusterRoleBindings"}}`
		global   = `{"metadata":{"name":"other","namespace":"other"},"spec":{"namespaceSelector":{"matchLabels":{"team":"ops"}}}}`
		anyNS    = `{"spec":{"namespaceSelector":{"any":true}}}`
		file     = `{"spec":{"endpoints":[{"port":"ok"},{"port":"other","bearerTokenFile":"/file"}]}}`
		shared   = `{"spec":{"namespaceSelector":{"any":true},"endpoints":[{"bearerTokenFile":"/file"}]}}`
	)
	cross := []string{"crossnamespace"}
	automatic := []string{"crossnamespace", "clusterrolebindings"}
	token := []string{"bearertokenfile"}
	both := []string{"crossnamespace", "bearertokenfile"}
	hints := map[string]string{
		"create/crossnamespace":      "Omit namespace selectors",
		"update/crossnamespace":      "even when removing a namespace selector",
		"delete/crossnamespace":      "stored resource has cross-namespace scope",
		"create/clusterrolebindings": "defaults to CreateClusterRoleBindings. Set NoClusterRoleBindings",
		"update/clusterrolebindings": "even switching to NoClusterRoleBindings requires this grant",
		"delete/clusterrolebindings": "stored stack uses automatic cluster-wide bindings",
		"create/bearertokenfile":     "a Role in the ServiceMonitor's namespace",
		"update/bearertokenfile":     "replace them with authorization.credentials",
	}
	check := func(t *testing.T, req admissionv1.AdmissionRequest, scopes []string) {
		t.Helper()
		verb, name := strings.ToLower(string(req.Operation)), req.Name
		if req.Operation == admissionv1.Create {
			name = ""
		}
		var required []authorizationv1.ResourceAttributes
		for _, sub := range append([]string{""}, scopes...) {
			required = append(required, authorizationv1.ResourceAttributes{
				Group: crAuthorizationGroup, Namespace: req.Namespace, Resource: req.Resource.Resource,
				Verb: verb, Name: name, Subresource: sub,
			})
		}
		// Start with native access alone and add one virtual grant at a time.
		for n := 0; n <= len(required); n++ {
			c.grants, c.checks = required[:n], nil
			response := hook.Handle(t.Context(), webhook.Request{AdmissionRequest: req})
			msg := denial(t, req, c)
			assert.Equal(t, response.Allowed, n == len(required), "grants: %v", c.grants)
			if response.Allowed {
				assert.Equal(t, msg, "")
				assert.DeepEqual(t, c.checks, required)
				return
			}
			assert.Equal(t, response.Result.Code, int32(http.StatusForbidden))
			assert.Equal(t, msg, response.Result.Message)
			missing := req.Resource.Resource
			if sub := required[n].Subresource; sub != "" {
				missing += "/" + sub
				assert.Assert(t, strings.Contains(msg, hints[verb+"/"+sub]), msg)
			}
			assert.Assert(t, strings.HasPrefix(msg, "COO requires "+verb+" permission on "+missing+"."+crAuthorizationGroup), msg)
		}
	}

	for _, tc := range []struct {
		name, resource, old, proposed string
		scopes                        []string
	}{
		{"local default", "monitoringstacks", "", `{"spec":{"resourceSelector":{}}}`, nil},
		{"local explicit", "monitoringstacks", "", `{"spec":{"namespaceSelector":null,"createClusterRoleBindings":"CreateClusterRoleBindings"}}`, nil},
		{"selected", "monitoringstacks", "", selected, cross},
		{"default bindings", "monitoringstacks", "", global, automatic},
		{"promote", "monitoringstacks", local, `{"spec":{"namespaceSelector":{},"createClusterRoleBindings":"CreateClusterRoleBindings"}}`, automatic},
		{"remove selector", "monitoringstacks", selected, local, cross},
		{"remove bindings", "monitoringstacks", global, selected, automatic},
		{"metadata only", "monitoringstacks", global, global, automatic},
		{"monitor empty", "servicemonitors", "", `{"spec":{"namespaceSelector":{}}}`, nil},
		{"monitor local", "servicemonitors", "", `{"spec":{"namespaceSelector":{"any":false,"matchNames":["workloads"]}}}`, nil},
		{"monitor any", "servicemonitors", "", anyNS, cross},
		{"monitor named", "servicemonitors", "", `{"spec":{"namespaceSelector":{"matchNames":["workloads","other"]}}}`, cross},
		{"absent spec", "servicemonitors", "", `{}`, nil},
		{"absent endpoints", "servicemonitors", "", local, nil},
		{"null endpoints", "servicemonitors", "", `{"spec":{"endpoints":null}}`, nil},
		{"empty endpoints", "servicemonitors", "", `{"spec":{"endpoints":[]}}`, nil},
		{"empty files", "servicemonitors", "", `{"spec":{"endpoints":[{},{"bearerTokenFile":""},{"bearerTokenFile":null}]}}`, nil},
		{"second endpoint", "servicemonitors", "", file, token},
		{"whitespace", "servicemonitors", "", `{"spec":{"endpoints":[{"bearerTokenFile":" "}]}}`, token},
		{"add file", "servicemonitors", local, file, token},
		{"keep file", "servicemonitors", file, file, token},
		{"remove file", "servicemonitors", file, `{"spec":{"endpoints":[{"port":"ok"}]}}`, nil},
		{"switch to Secret", "servicemonitors", file, `{"spec":{"endpoints":[{"authorization":{"credentials":{"name":"reader","key":"token"}}}]}}`, nil},
		{"cross-namespace file", "servicemonitors", "", shared, both},
		{"remove selector and set file", "servicemonitors", anyNS, file, both},
		{"other resource", "prometheuses", "", file, nil},
		{"prometheus local", "prometheuses", "", `{"spec":{"serviceMonitorSelector":{},"ruleNamespaceSelector":null,"alerting":{"alertmanagers":[{},{"namespace":"workloads"}]}}}`, nil},
		{"prometheus rules", "prometheuses", "", `{"spec":{"ruleNamespaceSelector":{}}}`, cross},
		{"prometheus endpoints", "prometheuses", "", `{"spec":{"alerting":{"alertmanagers":[{"namespace":"workloads"},{"namespace":"other"}]}}}`, cross},
		{"prometheus service", "prometheuses", "", `{"spec":{"serviceMonitorNamespaceSelector":{}}}`, cross},
		{"prometheus pod", "prometheuses", "", `{"spec":{"podMonitorNamespaceSelector":{}}}`, cross},
		{"agent probe", "prometheusagents", "", `{"spec":{"probeNamespaceSelector":{}}}`, cross},
		{"agent scrape", "prometheusagents", "", `{"spec":{"scrapeConfigNamespaceSelector":{}}}`, cross},
		{"alertmanager", "alertmanagers", `{"spec":{"alertmanagerConfigNamespaceSelector":{}}}`, local, cross},
		{"ruler", "thanosrulers", "", `{"spec":{"ruleNamespaceSelector":{}}}`, cross},
		{"delete local", "monitoringstacks", local, "", nil},
		{"delete selected", "monitoringstacks", selected, "", cross},
		{"delete global", "monitoringstacks", global, "", automatic},
		{"delete monitor", "servicemonitors", local, "", nil},
		{"delete legacy monitor", "servicemonitors", shared, "", cross},
		{"delete prometheus", "prometheuses", `{"spec":{"ruleNamespaceSelector":{}}}`, "", cross},
		{"delete agent", "prometheusagents", local, "", nil},
		{"delete alertmanager", "alertmanagers", `{"spec":{"alertmanagerConfigNamespaceSelector":{}}}`, "", cross},
		{"delete ruler", "thanosrulers", local, "", nil},
		{"delete installer", "observabilityinstallers", local, "", nil},
		{"delete perses", "perses", local, "", nil},
		{"delete dashboard", "persesdashboards", local, "", nil},
		{"delete datasource", "persesdatasources", local, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := admissionv1.AdmissionRequest{
				Name: "main", Namespace: "workloads", UserInfo: authenticationv1.UserInfo{Username: "alice"},
				Resource:  metav1.GroupVersionResource{Group: "monitoring.rhobs", Version: "v1", Resource: tc.resource},
				OldObject: runtime.RawExtension{Raw: []byte(tc.old)}, Object: runtime.RawExtension{Raw: []byte(tc.proposed)},
			}
			switch tc.resource {
			case "monitoringstacks", "prometheusagents":
				req.Resource.Version = "v1alpha1"
			case "observabilityinstallers":
				req.Resource.Group, req.Resource.Version = "observability.openshift.io", "v1alpha1"
			case "perses", "persesdashboards", "persesdatasources":
				req.Resource.Group, req.Resource.Version = "perses.dev", "v1alpha2"
			}
			switch {
			case tc.old == "":
				req.Operation = admissionv1.Create
			case tc.proposed == "":
				req.Operation = admissionv1.Delete
			default:
				req.Operation = admissionv1.Update
			}

			check(t, req, tc.scopes)
			if req.Operation == admissionv1.Delete {
				t.Run("collection", func(t *testing.T) {
					req.Name = ""
					check(t, req, tc.scopes)
				})
			}
		})
	}
}

func TestCRAdmissionBoundaries(t *testing.T) {
	policy := newAuthorizationPolicy(metav1.OwnerReference{})
	var rules []registration.RuleWithOperations
	for _, rule := range policy.Spec.MatchConstraints.ResourceRules {
		rules = append(rules, rule.RuleWithOperations)
	}
	assert.DeepEqual(t, newWebhookConfiguration("coo", metav1.OwnerReference{}).Webhooks[0].Rules, rules)
	denial := compileTestDenial(t, policy)
	req := admissionv1.AdmissionRequest{
		Operation: admissionv1.Update, Namespace: "workloads", Name: "main",
		Resource:  metav1.GroupVersionResource{Group: "monitoring.coreos.com", Version: "v1", Resource: "servicemonitors"},
		UserInfo:  authenticationv1.UserInfo{Username: "alice"},
		OldObject: runtime.RawExtension{Raw: []byte(`{"spec":{"endpoints":[{"bearerTokenFile":"/file"}]}}`)},
	}
	req.Object = req.OldObject
	assert.Equal(t, denial(t, req, &reviewClient{}), "")
	req.Resource.Group, req.Resource.Resource, req.SubResource = "monitoring.rhobs", "prometheuses", "status"
	assert.Equal(t, denial(t, req, &reviewClient{}), "")

	req.Operation, req.SubResource = admissionv1.Delete, ""
	req.Object.Raw, req.OldObject.Raw = nil, nil
	allow := authorizer.AuthorizerFunc(func(context.Context, authorizer.Attributes) (authorizer.Decision, string, error) {
		return authorizer.DecisionAllow, "", nil
	})
	hook, err := newCRWriteAuthorizer(&reviewClient{status: authorizationv1.SubjectAccessReviewStatus{Allowed: true}})
	assert.NilError(t, err)
	assert.Assert(t, denial(t, req, allow) != "", "cannot determine scope without oldObject")
	for _, old := range []string{"", "null", "{"} {
		req.OldObject.Raw = []byte(old)
		assert.Assert(t, !hook.Handle(t.Context(), webhook.Request{AdmissionRequest: req}).Allowed)
	}
}
