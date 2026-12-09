package tenantauth

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"k8s.io/apimachinery/pkg/util/sets"

	"github.com/kagent-dev/kagent/go/api/authorization"
	configv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/config/v1"
	"github.com/kagent-dev/kagent/go/core/pkg/auth"
)

// Authorizer applies OIDC group grants to Kagent's namespaced configuration.
type Authorizer struct {
	groupsClaim string
	adminGroups sets.Set[string]
	// grants maps each group to its namespaces across all tenants.
	grants map[string]sets.Set[string]
	// tenants maps each tenant ID to its groups' namespaces.
	tenants map[string]map[string]sets.Set[string]
	// allowWrites is false when configuration is managed as code.
	allowWrites bool
	// writerGroups, when non-empty, limits configuration writes to its members.
	writerGroups sets.Set[string]
}

var (
	_ auth.CollectionAuthorizer    = (*Authorizer)(nil)
	_ auth.NamespaceVisibility     = (*Authorizer)(nil)
	_ auth.ConfigurationWriteGuard = (*Authorizer)(nil)
)

// New compiles the configured group grants for use by request authorization.
func New(config *configv1.OIDCTenantAccess) *Authorizer {
	a := &Authorizer{
		groupsClaim:  cmp.Or(config.GetGroupsClaim(), "groups"),
		adminGroups:  sets.New(config.GetAdminGroups()...),
		grants:       make(map[string]sets.Set[string]),
		tenants:      make(map[string]map[string]sets.Set[string]),
		allowWrites:  config.AllowConfigurationWrites == nil || config.GetAllowConfigurationWrites(),
		writerGroups: sets.New(config.GetConfigurationWriterGroups()...),
	}
	for _, grant := range config.GetGrants() {
		grantNamespaces(a.grants, grant)
		if grant.Tenant != nil {
			if a.tenants[grant.GetTenant()] == nil {
				a.tenants[grant.GetTenant()] = make(map[string]sets.Set[string])
			}
			grantNamespaces(a.tenants[grant.GetTenant()], grant)
		}
	}
	return a
}

func grantNamespaces(grants map[string]sets.Set[string], grant *configv1.OIDCTenantNamespaceGrant) {
	for _, group := range grant.GetGroups() {
		if grants[group] == nil {
			grants[group] = sets.New[string]()
		}
		grants[group].Insert(grant.GetNamespaces()...)
	}
}

func (a *Authorizer) Check(ctx context.Context, principal auth.Principal, verb auth.Verb, resource auth.Resource) error {
	// Scheduled executions use the controller's existing internal identity.
	if session, ok := auth.AuthSessionFrom(ctx); ok && resource.Type == "Session" {
		if _, internal := session.(auth.ControlPlaneSession); internal {
			return nil
		}
	}
	namespaces, restricted := a.VisibleNamespaces(principal)
	if !restricted || allowedMemberOperation(namespaces, resource) {
		return nil
	}
	return fmt.Errorf("OIDC tenant access denied for %s on %s", verb, resource.Type)
}

func allowedMemberOperation(namespaces []string, resource auth.Resource) bool {
	if resource.Namespace != "" {
		return slices.Contains(namespaces, resource.Namespace)
	}
	if len(namespaces) == 0 {
		return false
	}
	// Record services enforce ownership independently. All-creators listing
	// and cluster-wide Substrate inventory are reserved for administrators.
	switch resource.Type {
	case "Session", "Checkpoint", "ScheduledRun", "Sandbox", "Memory", "SystemNamespaces", "SystemSummary":
		return true
	default:
		return false
	}
}

func (a *Authorizer) Scope(_ context.Context, principal auth.Principal, verb auth.Verb, resourceType string) (authorization.AuthorizationScope, error) {
	namespaces, restricted := a.VisibleNamespaces(principal)
	if !restricted {
		return authorization.AuthorizationScope{Kind: authorization.ScopeAll}, nil
	}
	if verb != auth.VerbList || len(namespaces) == 0 || !namespacedCollection(resourceType) {
		return authorization.AuthorizationScope{Kind: authorization.ScopeNone}, nil
	}
	return authorization.AuthorizationScope{
		Kind: authorization.ScopeAnyOf,
		AnyOf: []authorization.ScopeClause{{All: []authorization.ScopePredicate{{
			Attribute: authorization.AttributeNamespace,
			Operator:  authorization.ScopeIn,
			Values:    namespaces,
		}}}},
	}, nil
}

func namespacedCollection(resourceType string) bool {
	switch resourceType {
	case "Agent", "AgentTemplate", "Harness", "SandboxTemplate", "ModelConfig", "ModelProviderConfig",
		"EgressPolicy", "ToolServer", "PromptTemplate", "WorkerPool":
		return true
	default:
		return false
	}
}

// CanWriteConfiguration reports whether the caller may create, update or delete
// Kagent configuration through the API. Namespace grants still apply.
func (a *Authorizer) CanWriteConfiguration(principal auth.Principal) bool {
	if !a.allowWrites {
		return false
	}
	return a.writerGroups.Len() == 0 || slices.ContainsFunc(a.groups(principal), a.writerGroups.Has)
}

// VisibleNamespaces resolves a user's group grants for namespace discovery.
//
// A selected tenant narrows the result to that tenant's grants, including for an
// administrator, so the UI shows one tenant at a time on a shared controller. An
// unknown tenant, or one the caller has no group for, grants no namespaces.
func (a *Authorizer) VisibleNamespaces(principal auth.Principal) ([]string, bool) {
	groups := a.groups(principal)
	admin := slices.ContainsFunc(groups, a.adminGroups.Has)
	grants := a.grants
	if principal.Tenant != "" {
		grants = a.tenants[principal.Tenant]
	} else if admin {
		return nil, false
	}
	namespaces := sets.New[string]()
	for group, granted := range grants {
		if admin || slices.Contains(groups, group) {
			namespaces = namespaces.Union(granted)
		}
	}
	return sets.List(namespaces), true
}

func (a *Authorizer) groups(principal auth.Principal) []string {
	if !principal.OIDC {
		return nil
	}
	claims, ok := principal.Claims[a.groupsClaim].([]any)
	if !ok {
		return nil
	}
	groups := make([]string, 0, len(claims))
	for _, claim := range claims {
		group, ok := claim.(string)
		if !ok {
			return nil
		}
		groups = append(groups, group)
	}
	return groups
}
