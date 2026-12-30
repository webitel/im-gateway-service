package grpc

import (
	"go.uber.org/fx"

	"github.com/webitel/webitel-go-kit/infra/transport/grpcserver"

	impb "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	providerv1 "github.com/webitel/im-gateway-service/gen/go/provider/v1"
)

var Module = fx.Module("grpc",
	fx.Provide(
		NewMessageService,
		NewMessageHistoryService,
		NewUpdatesService,
		NewThreadService,
		NewThreadPermissionServer,
		NewThreadTagServer,
		NewThreadPreviewServer,
		NewContactSettingsServer,
		NewConversationServer,
	),
	fx.Invoke(
		RegisterMessageService,
		RegisterHistoryMessageService,
		RegisterUpdatesService,
		RegisterThreadService,
		RegisterThreadPermissionService,
		RegisterThreadTagService,
		RegisterThreadPreviewService,
		RegisterContactSettingsServer,
		RegisterConversationService,
	),
	fx.Provide(
		NewContactService,
		NewBotService,
		NewAccountService,
		newViaServer,
	),
	fx.Invoke(
		RegisterContactService,
		RegisterBotService,
		RegisterAccountService,
		RegisterViaServer,
	),
	fx.Provide(
		NewFacebookServiceHandler,
		NewInstagramServiceHandler,
		NewGateServiceHandler,
		NewWhatsAppServiceHandler,
		NewViberServiceHandler,
		NewViberBmServiceHandler,
		NewCustomServiceHandler,
		NewMetaAppServiceHandler,
		NewMetaOAuthServiceHandler,
	),
	fx.Invoke(
		RegisterFacebookServiceHandler,
		RegisterInstagramServiceHandler,
		RegisterGateServiceHandler,
		RegisterWhatsAppServiceHandler,
		RegisterViberServiceHandler,
		RegisterViberBmServiceHandler,
		RegisterCustomServiceHandler,
		RegisterMetaAppServiceHandler,
		RegisterMetaOAuthServiceHandler,
	),
)

func RegisterMessageService(
	server *grpcserver.Server,
	service *MessageService,
) {
	impb.RegisterMessageServer(server, service)
}

func RegisterHistoryMessageService(server *grpcserver.Server, service *MessageHistoryService) {
	impb.RegisterMessageHistoryServer(server, service)
}

func RegisterUpdatesService(server *grpcserver.Server, service *UpdatesService) {
	impb.RegisterUpdatesServer(server, service)
}

func RegisterContactService(server *grpcserver.Server, service *ContactService) {
	impb.RegisterContactsServer(server, service)
}

func RegisterBotService(server *grpcserver.Server, service *BotService) {
	impb.RegisterBotsServer(server, service)
}

func RegisterAccountService(server *grpcserver.Server, service *AccountService) {
	impb.RegisterAccountServer(server, service)
}

func RegisterThreadService(server *grpcserver.Server, service *ThreadService) {
	impb.RegisterThreadManagementServer(server, service)
}

func RegisterThreadPermissionService(server *grpcserver.Server, service *ThreadPermissionServer) {
	impb.RegisterThreadPermissionServer(server, service)
}

func RegisterThreadTagService(server *grpcserver.Server, service *ThreadTagServer) {
	impb.RegisterThreadTagManagementServer(server, service)
}

func RegisterThreadPreviewService(server *grpcserver.Server, service *ThreadPreviewServer) {
	impb.RegisterThreadPreviewServiceServer(server, service)
}

func RegisterConversationService(server *grpcserver.Server, service *ConversationServer) {
	impb.RegisterConversationServiceServer(server, service)
}

func RegisterContactSettingsServer(server *grpcserver.Server, service *ContactSettingsServer) {
	impb.RegisterContactSettingsManagementServer(server, service)
}

func RegisterViaServer(server *grpcserver.Server, service *ViaServer) {
	impb.RegisterViasServiceServer(server, service)
}

func RegisterFacebookServiceHandler(server *grpcserver.Server, h *FacebookServiceHandler) {
	providerv1.RegisterFacebookServiceServer(server, h)
}

func RegisterInstagramServiceHandler(server *grpcserver.Server, h *InstagramServiceHandler) {
	providerv1.RegisterInstagramServiceServer(server, h)
}

func RegisterGateServiceHandler(server *grpcserver.Server, h *GateServiceHandler) {
	providerv1.RegisterGateServiceServer(server, h)
}

func RegisterWhatsAppServiceHandler(server *grpcserver.Server, h *WhatsAppServiceHandler) {
	providerv1.RegisterWhatsAppServiceServer(server, h)
}

func RegisterViberServiceHandler(server *grpcserver.Server, h *ViberServiceHandler) {
	providerv1.RegisterViberServiceServer(server, h)
}

func RegisterViberBmServiceHandler(server *grpcserver.Server, h *ViberBmServiceHandler) {
	providerv1.RegisterViberBmServiceServer(server, h)
}

func RegisterCustomServiceHandler(server *grpcserver.Server, h *CustomServiceHandler) {
	providerv1.RegisterCustomServiceServer(server, h)
}

func RegisterMetaAppServiceHandler(server *grpcserver.Server, h *MetaAppServiceHandler) {
	providerv1.RegisterMetaAppServiceServer(server, h)
}

func RegisterMetaOAuthServiceHandler(server *grpcserver.Server, h *MetaOAuthServiceHandler) {
	providerv1.RegisterMetaOAuthServiceServer(server, h)
}
