package dto

import "google.golang.org/grpc/metadata"

type GrantTyper interface {
	isGrantType()
}

type TokenRequest struct {
	State        string
	Scope        []string
	ClientID     string
	ClientSecret string
	GrantType    GrantTyper
	Headers      metadata.MD
}

type IdentityGrant struct {
	Iss                 string
	Sub                 string
	Name                string
	GivenName           string
	MiddleName          string
	FamilyName          string
	Birthdate           string
	Zoneinfo            string
	Profile             string
	Picture             string
	Gender              string
	Locale              string
	Email               string
	EmailVerified       bool
	PhoneNumber         string
	PhoneNumberVerified bool
	Metadata            map[string]any
}

func (i *IdentityGrant) isGrantType() {
}

type Code struct {
	Code string
}

func (i *Code) isGrantType() {
}

type RefreshToken struct {
	RefreshToken string
}

func (i *RefreshToken) isGrantType() {
}

// LinkIdentityRequest links the anonymous (guest) identity to the authenticated (JWT) Contact.
type LinkIdentityRequest struct {
	// GuestAccessToken is the access token of the guest Authorization (source) ;
	// empty on retry of a pending link.
	GuestAccessToken string
	// State is the opaque state of a pending link to retry ; OPTIONAL.
	State string
	// Headers are the incoming request headers (customer JWT, client, device).
	Headers metadata.MD
}

// LinkIdentityResult is the result of the identity link.
type LinkIdentityResult struct {
	// Authorization (Session) of the target (JWT) Contact.
	Authorization *Authorization
	// Source is the guest Contact that was linked.
	Source *AuthContact
	// Target is the authenticated Contact linked to.
	Target *AuthContact
	// AlreadyLinked reports the source was already linked to the target before.
	AlreadyLinked bool
	// Pending reports the hand-over (threads, contact link) is not completed yet.
	Pending bool
}

//nolint:revive // field names mirror the im-auth proto messages for goverter auto-mapping.
type Authorization struct {
	Dc      int64
	Id      string
	Date    int64
	Name    string
	AppId   string
	Device  *Device
	Contact *AuthContact
	Token   *AccessToken
	Current bool
	// Voip is the VoIP / SIP account of this session (device) ; OPTIONAL.
	Voip *VoipAccount

	Permissions []string
}

//nolint:revive // field names mirror the im-auth proto messages for goverter auto-mapping.
type Device struct {
	Id  string
	Ip  string
	App *UserAgent
}

//nolint:revive // field names mirror the im-auth proto messages for goverter auto-mapping.
type UserAgent struct {
	Name      string
	Version   string
	Os        string
	OsVersion string
	Device    string
	Mobile    bool
	Tablet    bool
	Desktop   bool
	Bot       bool
	String_   string
}

//nolint:revive // field names mirror the im-auth proto messages for goverter auto-mapping.
type AuthContact struct {
	Dc                  int64
	Id                  string
	Iss                 string
	Sub                 string
	App                 string
	Type                string
	Name                string
	ChatName            string
	GivenName           string
	MiddleName          string
	FamilyName          string
	Username            string
	Birthdate           string
	Zoneinfo            string
	Profile             string
	Picture             string
	Gender              string
	Locale              string
	Email               string
	EmailVerified       bool
	PhoneNumber         string
	PhoneNumberVerified bool
	Metadata            map[string]any
	CreatedAt           int64
	UpdatedAt           int64
	DeletedAt           int64
}

type AccessToken struct {
	TokenType    string
	AccessToken  string
	RefreshToken string
	ExpiresIn    int32
	Scope        []string
	State        string
}

// RegisterDeviceRequest represents the subscription request for PUSH notifications.
// It mirrors the structure of the gRPC RegisterDeviceRequest.
type RegisterDeviceRequest struct {
	// Push defines the PUSH notification subscription details ; OPTIONAL.
	Push *PUSHSubscription
	// Voip defines the VoIP PUSH (incoming calls) subscription details ; OPTIONAL.
	Voip *PUSHSubscription
}

// RegisterDeviceResponse is the result of a successful device registration.
type RegisterDeviceResponse struct{}

// UnregisterDeviceRequest represents the request to remove a PUSH subscription.
// It mirrors the structure of the gRPC UnregisterDeviceRequest.
type UnregisterDeviceRequest struct {
	// Push defines the PUSH notification subscription to be removed.
	Push *PUSHSubscription
	// Voip defines the VoIP PUSH (incoming calls) subscription to be removed.
	Voip *PUSHSubscription
}

// UnregisterDeviceResponse is the result of a successful device unregistration.
type UnregisterDeviceResponse struct{}

// PUSHSubscription holds the transport-specific data for PUSH notifications.
// It corresponds to the PUSHSubscription message in the device_push.proto.
type PUSHSubscription struct {
	// Provider represents the push service provider (e.g., "fcm", "apns").
	Provider string
	// Token is the unique identifier generated by the push provider for the device.
	Token string
	// Parameters contains additional metadata required by the specific push provider.
	Parameters map[string]any
}

// VoipAccount is the VoIP / SIP account of the session (device).
// It mirrors the VoipAccount message of the voip.proto.
//
//nolint:revive // field names mirror the im-auth proto messages for goverter auto-mapping.
type VoipAccount struct {
	Proxy       []string
	Realm       string
	UserId      string
	AuthId      string
	Secret      string
	Video       bool
	WsUri       string
	IceServers  []*IceServer
	DisplayName string
	Registrar   string
	Expires     int32
	Media       *VoipMedia
}

// IceServer is the STUN / TURN server (RTCIceServer) description.
type IceServer struct {
	Urls       []string
	Username   string
	Credential string
	ExpiresAt  int64
}

// VoipMedia holds the media (SRTP, codecs) VoIP settings.
type VoipMedia struct {
	// Srtp is the SRTPMode enum value.
	Srtp int32
	// Keying is the list of the SRTPKeying enum values.
	Keying []int32
	Codecs []string
}
