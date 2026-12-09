package grpcserver

import (
	"context"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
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
	policy := runtimeauth.NewAuthorizer(tenantauth.New(&configv1.OIDCTenantAccess{
		Grants: []*configv1.OIDCTenantNamespaceGrant{
			{Groups: []string{"group-a"}, Namespaces: []string{"team-a"}},
			{Groups: []string{"group-b"}, Namespaces: []string{"team-b"}},
		},
	}), nil)
	connection := newConfigurationConnection(t, kubeClient, func(config *Config) {
		config.Authenticator = authimpl.NewProxyAuthenticator("")
		config.AgentTemplateService = kubecrud.NewService(kubeClient, policy, &v1alpha3.AgentTemplate{}, &v1alpha3.AgentTemplateList{}, agentTemplateKind)
		config.SystemService = system.NewService(kubeClient, []string{"team-a", "team-b"}, policy, nil)
	})
	templates := apiv1.NewAgentTemplateServiceClient(connection)
	teamA := tenantProxyContext(t, "group-a")
	teamB := tenantProxyContext(t, "group-b")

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

// The gRPC listener receives credentials from a trusted upstream proxy in this test.
func tenantProxyContext(t *testing.T, group string) context.Context {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": group, "iss": "https://id.example.test", "groups": []string{group},
	})
	signed, err := token.SignedString([]byte("tenant-authorization-test"))
	require.NoError(t, err)
	return metadata.NewOutgoingContext(t.Context(), metadata.Pairs("authorization", "Bearer "+signed))
}
