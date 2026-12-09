package grpcserver

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
	"github.com/kagent-dev/kagent/go/core/pkg/auth"
)

// configurationWriteMethods create, update or delete Kagent configuration
// resources. Conversations, schedules, checkpoints and sandboxes are not
// configuration and stay writable when configuration is managed as code.
var configurationWriteMethods = map[string]bool{
	apiv1.AgentService_CreateAgent_FullMethodName:                     true,
	apiv1.AgentService_UpdateAgent_FullMethodName:                     true,
	apiv1.AgentService_DeleteAgent_FullMethodName:                     true,
	apiv1.AgentTemplateService_CreateAgentTemplate_FullMethodName:     true,
	apiv1.AgentTemplateService_UpdateAgentTemplate_FullMethodName:     true,
	apiv1.AgentTemplateService_DeleteAgentTemplate_FullMethodName:     true,
	apiv1.HarnessService_CreateHarness_FullMethodName:                 true,
	apiv1.HarnessService_UpdateHarness_FullMethodName:                 true,
	apiv1.HarnessService_DeleteHarness_FullMethodName:                 true,
	apiv1.SandboxTemplateService_CreateSandboxTemplate_FullMethodName: true,
	apiv1.SandboxTemplateService_DeleteSandboxTemplate_FullMethodName: true,
	apiv1.EgressPolicyService_CreateEgressPolicy_FullMethodName:       true,
	apiv1.EgressPolicyService_UpdateEgressPolicy_FullMethodName:       true,
	apiv1.EgressPolicyService_DeleteEgressPolicy_FullMethodName:       true,
	apiv1.ModelService_CreateModelConfig_FullMethodName:               true,
	apiv1.ModelService_UpdateModelConfig_FullMethodName:               true,
	apiv1.ModelService_DeleteModelConfig_FullMethodName:               true,
	apiv1.ToolService_CreateToolServer_FullMethodName:                 true,
	apiv1.ToolService_DeleteToolServer_FullMethodName:                 true,
	apiv1.PromptTemplateService_CreatePromptTemplate_FullMethodName:   true,
	apiv1.PromptTemplateService_UpdatePromptTemplate_FullMethodName:   true,
	apiv1.PromptTemplateService_DeletePromptTemplate_FullMethodName:   true,
}

// configurationWriteUnaryInterceptor runs after authentication and rejects
// configuration writes from callers that the guard keeps read-only.
func configurationWriteUnaryInterceptor(guard auth.ConfigurationWriteGuard) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if guard != nil && configurationWriteMethods[info.FullMethod] {
			session, ok := auth.AuthSessionFrom(ctx)
			if !ok || session == nil || !guard.CanWriteConfiguration(session.Principal()) {
				return nil, status.Error(codes.PermissionDenied, "Kagent configuration is managed as code; change it through Kubernetes")
			}
		}
		return handler(ctx, req)
	}
}
