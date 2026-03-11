package proxy

import "testing"

func TestSocks5SpecValidateAcceptsLocalNoAuthProxy(t *testing.T) {
	t.Parallel()

	spec := Socks5Spec{
		ID:           "dev-proxy",
		PeerID:       "peer-db",
		BindHost:     "127.0.0.1",
		BindPort:     1080,
		EnableNoAuth: true,
	}

	if err := spec.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if got := spec.Address(); got != "127.0.0.1:1080" {
		t.Fatalf("Address() = %s, want 127.0.0.1:1080", got)
	}
}

func TestSocks5SpecValidateRejectsPublicBindByDefault(t *testing.T) {
	t.Parallel()

	spec := Socks5Spec{
		ID:           "public-proxy",
		PeerID:       "peer-db",
		BindHost:     "0.0.0.0",
		BindPort:     1080,
		EnableNoAuth: true,
	}

	if err := spec.Validate(); err != ErrPublicProxyBindRequiresOptIn {
		t.Fatalf("Validate() error = %v, want %v", err, ErrPublicProxyBindRequiresOptIn)
	}
}

func TestSocks5SpecValidateRejectsUDPAssociateForPhaseOne(t *testing.T) {
	t.Parallel()

	spec := Socks5Spec{
		ID:                 "udp-proxy",
		PeerID:             "peer-db",
		BindHost:           "127.0.0.1",
		BindPort:           1080,
		EnableNoAuth:       true,
		EnableUDPAssociate: true,
	}

	if err := spec.Validate(); err != ErrUDPAssociateNotSupported {
		t.Fatalf("Validate() error = %v, want %v", err, ErrUDPAssociateNotSupported)
	}
}

func TestSocks5SpecValidateAllowsPublicBindWithOptIn(t *testing.T) {
	t.Parallel()

	spec := Socks5Spec{
		ID:              "public-proxy",
		PeerID:          "peer-db",
		BindHost:        "0.0.0.0",
		BindPort:        1080,
		AllowPublicBind: true,
		EnableNoAuth:    true,
	}

	if err := spec.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestSocks5SpecValidateRejectsMissingRequiredFields(t *testing.T) {
	t.Parallel()

	spec := Socks5Spec{}
	if err := spec.Validate(); err != ErrEmptyProxyID {
		t.Fatalf("Validate() error = %v, want %v", err, ErrEmptyProxyID)
	}

	spec.ID = "dev-proxy"
	if err := spec.Validate(); err != ErrEmptyPeerID {
		t.Fatalf("Validate() error = %v, want %v", err, ErrEmptyPeerID)
	}

	spec.PeerID = "peer-db"
	if err := spec.Validate(); err != ErrEmptyBindHost {
		t.Fatalf("Validate() error = %v, want %v", err, ErrEmptyBindHost)
	}

	spec.BindHost = "127.0.0.1"
	if err := spec.Validate(); err != ErrZeroBindPort {
		t.Fatalf("Validate() error = %v, want %v", err, ErrZeroBindPort)
	}
}

func TestSocks5SpecValidateRejectsUnsupportedAuthModesInPhaseOne(t *testing.T) {
	t.Parallel()

	spec := Socks5Spec{
		ID:       "dev-proxy",
		PeerID:   "peer-db",
		BindHost: "127.0.0.1",
		BindPort: 1080,
	}
	if err := spec.Validate(); err != ErrNoSupportedAuthMethod {
		t.Fatalf("Validate() error = %v, want %v", err, ErrNoSupportedAuthMethod)
	}

	spec.EnableUserPass = true
	if err := spec.Validate(); err != ErrUserPassNotSupported {
		t.Fatalf("Validate() error = %v, want %v", err, ErrUserPassNotSupported)
	}
}
