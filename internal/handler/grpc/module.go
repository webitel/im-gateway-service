package grpc

import (
	"go.uber.org/fx"

	impb "github.com/webitel/im-gateway-service/gen/go/gateway/v1"
	providerv1 "github.com/webitel/im-gateway-service/gen/go/provider/v1"
	grpcsrv "github.com/webitel/im-gateway-service/infra/server/grpc"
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
	server *grpcsrv.Server,
	service *MessageService,
) {
	impb.RegisterMessageServer(server.Server, service)
}

func RegisterHistoryMessageService(server *grpcsrv.Server, service *MessageHistoryService) {
	impb.RegisterMessageHistoryServer(server, service)
}

func RegisterUpdatesService(server *grpcsrv.Server, service *UpdatesService) {
	impb.RegisterUpdatesServer(server, service)
}

func RegisterContactService(server *grpcsrv.Server, service *ContactService) {
	impb.RegisterContactsServer(server, service)
}

func RegisterBotService(server *grpcsrv.Server, service *BotService) {
	impb.RegisterBotsServer(server, service)
}

func RegisterAccountService(server *grpcsrv.Server, service *AccountService) {
	impb.RegisterAccountServer(server, service)
}

func RegisterThreadService(server *grpcsrv.Server, service *ThreadService) {
	impb.RegisterThreadManagementServer(server, service)
}

func RegisterThreadPermissionService(server *grpcsrv.Server, service *ThreadPermissionServer) {
	impb.RegisterThreadPermissionServer(server, service)
}

func RegisterThreadTagService(server *grpcsrv.Server, service *ThreadTagServer) {
	impb.RegisterThreadTagManagementServer(server, service)
}

func RegisterThreadPreviewService(server *grpcsrv.Server, service *ThreadPreviewServer) {
	impb.RegisterThreadPreviewServiceServer(server, service)
}

func RegisterConversationService(server *grpcsrv.Server, service *ConversationServer) {
	impb.RegisterConversationServiceServer(server, service)
}

func RegisterContactSettingsServer(server *grpcsrv.Server, service *ContactSettingsServer) {
	impb.RegisterContactSettingsManagementServer(server, service)
}

func RegisterViaServer(server *grpcsrv.Server, service *ViaServer) {
	impb.RegisterViasServiceServer(server, service)
}

func RegisterFacebookServiceHandler(server *grpcsrv.Server, h *FacebookServiceHandler) {
	providerv1.RegisterFacebookServiceServer(server.Server, h)
}

func RegisterInstagramServiceHandler(server *grpcsrv.Server, h *InstagramServiceHandler) {
	providerv1.RegisterInstagramServiceServer(server.Server, h)
}

func RegisterGateServiceHandler(server *grpcsrv.Server, h *GateServiceHandler) {
	providerv1.RegisterGateServiceServer(server.Server, h)
}

func RegisterWhatsAppServiceHandler(server *grpcsrv.Server, h *WhatsAppServiceHandler) {
	providerv1.RegisterWhatsAppServiceServer(server.Server, h)
}

func RegisterViberServiceHandler(server *grpcsrv.Server, h *ViberServiceHandler) {
	providerv1.RegisterViberServiceServer(server.Server, h)
}

func RegisterViberBmServiceHandler(server *grpcsrv.Server, h *ViberBmServiceHandler) {
	providerv1.RegisterViberBmServiceServer(server.Server, h)
}

func RegisterCustomServiceHandler(server *grpcsrv.Server, h *CustomServiceHandler) {
	providerv1.RegisterCustomServiceServer(server.Server, h)
}

func RegisterMetaAppServiceHandler(server *grpcsrv.Server, h *MetaAppServiceHandler) {
	providerv1.RegisterMetaAppServiceServer(server.Server, h)
}

func RegisterMetaOAuthServiceHandler(server *grpcsrv.Server, h *MetaOAuthServiceHandler) {
	providerv1.RegisterMetaOAuthServiceServer(server.Server, h)
}
