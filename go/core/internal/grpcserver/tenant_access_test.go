package grpcserver

import (
	"context"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
	configv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/config/v1"
	"github.com/kagent-dev/kagent/go/api/v1alpha3"
	authimpl "github.com/kagent-dev/kagent/go/core/internal/httpserver/auth"
	"github.com/kagent-dev/kagent/go/core/internal/oidctest"
	"github.com/kagent-dev/kagent/go/core/internal/runtimeauth"
	"github.com/kagent-dev/kagent/go/core/internal/service/kubecrud"
	"github.com/kagent-dev/kagent/go/core/internal/service/system"
	"github.com/kagent-dev/kagent/go/core/internal/tenantauth"
)

func TestOIDCTenantAccessOverGRPC(t *testing.T) {
	environment := &envtest.Environment{
		CRDDirectoryPaths:     []string{"../../../../helm/kagent-crds/templates/api.kagent.dev_agenttemplates.yaml"},
		ErrorIfCRDPathMissing: true,
	}
	config, err := environment.Start()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, environment.Stop()) })
	scheme := runtime.NewScheme()
	require.NoError(t, corev1.AddToScheme(scheme))
	require.NoError(t, v1alpha3.AddToScheme(scheme))
	kubeClient, err := client.New(config, client.Options{Scheme: scheme})
	require.NoError(t, err)

	for _, namespace := range []string{"team-a", "team-b"} {
		require.NoError(t, kubeClient.Create(t.Context(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}}))
		require.NoError(t, kubeClient.Create(t.Context(), testAgentTemplate(namespace, "assistant", "model")))
	}
	issuer := oidctest.NewIssuer(t)
	tenantA, tenantB := "tenant-a", "tenant-b"
	policy := runtimeauth.NewAuthorizer(tenantauth.New(&configv1.OIDCTenantAccess{
		IssuerUrl: issuer.URL,
		ClientId:  "kagent",
		Grants: []*configv1.OIDCTenantNamespaceGrant{
			{Tenant: &tenantA, Groups: []string{"group-a"}, Namespaces: []string{"team-a"}},
			{Tenant: &tenantB, Groups: []string{"group-b"}, Namespaces: []string{"team-b"}},
		},
	}), nil)
	connection := newConfigurationConnection(t, kubeClient, func(config *Config) {
		config.Authenticator = authimpl.NewProxyAuthenticator("").WithTokenVerifier(authimpl.NewOIDCVerifier(issuer.URL, "kagent", issuer.Client()))
		config.AgentTemplateService = kubecrud.NewService(kubeClient, policy, &v1alpha3.AgentTemplate{}, &v1alpha3.AgentTemplateList{}, agentTemplateKind)
		config.SystemService = system.NewService(kubeClient, []string{"team-a", "team-b"}, policy, nil)
	})
	templates := apiv1.NewAgentTemplateServiceClient(connection)
	teamA := tenantProxyContext(t, issuer.IDToken(t, "kagent", jwt.MapClaims{"sub": "alice", "groups": []string{"group-a"}}))
	teamB := tenantProxyContext(t, issuer.IDToken(t, "kagent", jwt.MapClaims{"sub": "bob", "groups": []string{"group-b"}}))
	bothTeams := issuer.IDToken(t, "kagent", jwt.MapClaims{"sub": "carol", "groups": []string{"group-a", "group-b"}})

	t.Run("Given templates for two tenants, when the first tenant lists templates, assert that only its template is returned", func(t *testing.T) {
		result, err := templates.ListAgentTemplates(teamA, &apiv1.ListAgentTemplatesRequest{})
		require.NoError(t, err)
		require.Len(t, result.GetAgentTemplates(), 1)
		require.Equal(t, "team-a", result.GetAgentTemplates()[0].GetRef().GetNamespace())
	})

	t.Run("Given two tenants' namespaces, when a member lists namespaces, assert that only their namespace is returned", func(t *testing.T) {
		systemClient := apiv1.NewSystemServiceClient(connection)
		result, err := systemClient.ListNamespaces(teamA, &apiv1.ListNamespacesRequest{})
		require.NoError(t, err)
		require.Len(t, result.GetNamespaces(), 1)
		require.Equal(t, "team-a", result.GetNamespaces()[0].GetName())
	})

	t.Run("Given a template owned by the second tenant, when the first tenant attempts CRUD operations, assert that each request is denied", func(t *testing.T) {
		ref := &apiv1.ResourceReference{Namespace: "team-b", Name: "assistant"}
		resource := structured(t, testAgentTemplate("team-b", "assistant", "updated-model"), agentTemplateKind)
		_, err := templates.GetAgentTemplate(teamA, &apiv1.GetAgentTemplateRequest{Ref: ref})
		assertCode(t, err, codes.PermissionDenied)
		_, err = templates.UpdateAgentTemplate(teamA, &apiv1.UpdateAgentTemplateRequest{Ref: ref, Resource: resource})
		assertCode(t, err, codes.PermissionDenied)
		_, err = templates.DeleteAgentTemplate(teamA, &apiv1.DeleteAgentTemplateRequest{Ref: ref})
		assertCode(t, err, codes.PermissionDenied)
		_, err = templates.CreateAgentTemplate(teamA, &apiv1.CreateAgentTemplateRequest{
			Ref:      &apiv1.ResourceReference{Namespace: "team-b", Name: "another-template"},
			Resource: structured(t, testAgentTemplate("team-b", "another-template", "model"), agentTemplateKind),
		})
		assertCode(t, err, codes.PermissionDenied)

		result, err := templates.GetAgentTemplate(teamB, &apiv1.GetAgentTemplateRequest{Ref: ref})
		require.NoError(t, err)
		require.Equal(t, "model", result.GetAgentTemplate().GetModelConfigRef().GetName())
	})

	t.Run("Given a token with forged groups, when its holder lists templates, assert that the controller rejects it", func(t *testing.T) {
		forged := tenantProxyContext(t, issuer.ForgedIDToken(t, "kagent", jwt.MapClaims{"sub": "mallory", "groups": []string{"group-b"}}))
		_, err := templates.ListAgentTemplates(forged, &apiv1.ListAgentTemplatesRequest{})
		assertCode(t, err, codes.Unauthenticated)
	})

	t.Run("Given a member of both tenants, when they select the first tenant, assert that templates, namespaces and writes are limited to it", func(t *testing.T) {
		selected := tenantProxyContext(t, bothTeams, tenantA)
		result, err := templates.ListAgentTemplates(selected, &apiv1.ListAgentTemplatesRequest{})
		require.NoError(t, err)
		require.Len(t, result.GetAgentTemplates(), 1)
		require.Equal(t, "team-a", result.GetAgentTemplates()[0].GetRef().GetNamespace())

		namespaces, err := apiv1.NewSystemServiceClient(connection).ListNamespaces(selected, &apiv1.ListNamespacesRequest{})
		require.NoError(t, err)
		require.Len(t, namespaces.GetNamespaces(), 1)
		require.Equal(t, "team-a", namespaces.GetNamespaces()[0].GetName())

		_, err = templates.DeleteAgentTemplate(selected, &apiv1.DeleteAgentTemplateRequest{Ref: &apiv1.ResourceReference{Namespace: "team-b", Name: "assistant"}})
		assertCode(t, err, codes.PermissionDenied)

		all, err := templates.ListAgentTemplates(tenantProxyContext(t, bothTeams), &apiv1.ListAgentTemplatesRequest{})
		require.NoError(t, err)
		require.Len(t, all.GetAgentTemplates(), 2)
	})

	t.Run("Given a tenant member, when they update their own template, assert that the new configuration is stored", func(t *testing.T) {
		ref := &apiv1.ResourceReference{Namespace: "team-b", Name: "assistant"}
		result, err := templates.UpdateAgentTemplate(teamB, &apiv1.UpdateAgentTemplateRequest{
			Ref:      ref,
			Resource: structured(t, testAgentTemplate("team-b", "assistant", "updated-model"), agentTemplateKind),
		})
		require.NoError(t, err)
		require.Equal(t, "updated-model", result.GetAgentTemplate().GetModelConfigRef().GetName())
	})
}

func TestConfigurationManagedAsCodeOverGRPC(t *testing.T) {
	environment := &envtest.Environment{
		CRDDirectoryPaths:     []string{"../../../../helm/kagent-crds/templates/api.kagent.dev_agenttemplates.yaml"},
		ErrorIfCRDPathMissing: true,
	}
	config, err := environment.Start()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, environment.Stop()) })
	scheme := runtime.NewScheme()
	require.NoError(t, corev1.AddToScheme(scheme))
	require.NoError(t, v1alpha3.AddToScheme(scheme))
	kubeClient, err := client.New(config, client.Options{Scheme: scheme})
	require.NoError(t, err)
	require.NoError(t, kubeClient.Create(t.Context(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "team-a"}}))
	require.NoError(t, kubeClient.Create(t.Context(), testAgentTemplate("team-a", "assistant", "model")))

	issuer := oidctest.NewIssuer(t)
	allowWrites := true
	policy := runtimeauth.NewAuthorizer(tenantauth.New(&configv1.OIDCTenantAccess{
		IssuerUrl:                 issuer.URL,
		ClientId:                  "kagent",
		AdminGroups:               []string{"platform"},
		AllowConfigurationWrites:  &allowWrites,
		ConfigurationWriterGroups: []string{"editors"},
		Grants:                    []*configv1.OIDCTenantNamespaceGrant{{Groups: []string{"group-a", "editors"}, Namespaces: []string{"team-a"}}},
	}), nil)
	connection := newConfigurationConnection(t, kubeClient, func(config *Config) {
		config.Authenticator = authimpl.NewProxyAuthenticator("").WithTokenVerifier(authimpl.NewOIDCVerifier(issuer.URL, "kagent", issuer.Client()))
		config.ConfigurationWrites = policy
		config.AgentTemplateService = kubecrud.NewService(kubeClient, policy, &v1alpha3.AgentTemplate{}, &v1alpha3.AgentTemplateList{}, agentTemplateKind)
		config.SystemService = system.NewService(kubeClient, []string{"team-a"}, policy, nil)
	})
	templates := apiv1.NewAgentTemplateServiceClient(connection)
	systemClient := apiv1.NewSystemServiceClient(connection)
	ref := &apiv1.ResourceReference{Namespace: "team-a", Name: "assistant"}
	member := tenantProxyContext(t, issuer.IDToken(t, "kagent", jwt.MapClaims{"sub": "alice", "groups": []string{"group-a"}}))
	admin := tenantProxyContext(t, issuer.IDToken(t, "kagent", jwt.MapClaims{"sub": "root", "groups": []string{"platform"}}))
	editor := tenantProxyContext(t, issuer.IDToken(t, "kagent", jwt.MapClaims{"sub": "erin", "groups": []string{"editors"}}))

	scenarios := []struct {
		name string
		ctx  context.Context
	}{
		{name: "Given writes limited to an editor group, when a namespace member outside it edits configuration, assert that each write is denied but reads still work", ctx: member},
		{name: "Given writes limited to an editor group, when an administrator outside it edits configuration, assert that each write is denied but reads still work", ctx: admin},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			_, err := templates.CreateAgentTemplate(scenario.ctx, &apiv1.CreateAgentTemplateRequest{
				Ref:      &apiv1.ResourceReference{Namespace: "team-a", Name: "another-template"},
				Resource: structured(t, testAgentTemplate("team-a", "another-template", "model"), agentTemplateKind),
			})
			assertCode(t, err, codes.PermissionDenied)
			_, err = templates.UpdateAgentTemplate(scenario.ctx, &apiv1.UpdateAgentTemplateRequest{Ref: ref, Resource: structured(t, testAgentTemplate("team-a", "assistant", "updated-model"), agentTemplateKind)})
			assertCode(t, err, codes.PermissionDenied)
			_, err = templates.DeleteAgentTemplate(scenario.ctx, &apiv1.DeleteAgentTemplateRequest{Ref: ref})
			assertCode(t, err, codes.PermissionDenied)

			result, err := templates.GetAgentTemplate(scenario.ctx, &apiv1.GetAgentTemplateRequest{Ref: ref})
			require.NoError(t, err)
			require.Equal(t, "model", result.GetAgentTemplate().GetModelConfigRef().GetName())
			user, err := systemClient.GetCurrentUser(scenario.ctx, &apiv1.GetCurrentUserRequest{})
			require.NoError(t, err)
			require.True(t, user.GetConfigurationReadOnly())
		})
	}

	t.Run("Given writes limited to an editor group, when one of its members updates a template in a granted namespace, assert that the update is stored", func(t *testing.T) {
		user, err := systemClient.GetCurrentUser(editor, &apiv1.GetCurrentUserRequest{})
		require.NoError(t, err)
		require.False(t, user.GetConfigurationReadOnly())
		result, err := templates.UpdateAgentTemplate(editor, &apiv1.UpdateAgentTemplateRequest{Ref: ref, Resource: structured(t, testAgentTemplate("team-a", "assistant", "edited-model"), agentTemplateKind)})
		require.NoError(t, err)
		require.Equal(t, "edited-model", result.GetAgentTemplate().GetModelConfigRef().GetName())
	})
}

func TestConfigurationWriteMethodsCoverConfigurationServices(t *testing.T) {
	services := []grpc.ServiceDesc{
		apiv1.AgentService_ServiceDesc, apiv1.AgentTemplateService_ServiceDesc, apiv1.HarnessService_ServiceDesc,
		apiv1.SandboxTemplateService_ServiceDesc, apiv1.EgressPolicyService_ServiceDesc, apiv1.ModelService_ServiceDesc,
		apiv1.ToolService_ServiceDesc, apiv1.PromptTemplateService_ServiceDesc,
	}
	writes := map[string]bool{}
	for _, service := range services {
		for _, method := range service.Methods {
			if strings.HasPrefix(method.MethodName, "Create") || strings.HasPrefix(method.MethodName, "Update") || strings.HasPrefix(method.MethodName, "Delete") {
				writes["/"+service.ServiceName+"/"+method.MethodName] = true
			}
		}
		require.Empty(t, service.Streams, "%s streams are not guarded as configuration writes", service.ServiceName)
	}
	require.Equal(t, writes, configurationWriteMethods)
}

// tenantProxyContext sends the ID token that the proxy forwards, and the tenant the UI selected.
func tenantProxyContext(t *testing.T, idToken string, tenant ...string) context.Context {
	t.Helper()
	pairs := []string{"authorization", "Bearer " + idToken}
	for _, selected := range tenant {
		pairs = append(pairs, "x-kagent-tenant", selected)
	}
	return metadata.NewOutgoingContext(t.Context(), metadata.Pairs(pairs...))
}
