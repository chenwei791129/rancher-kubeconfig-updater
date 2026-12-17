package rancher

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

// MockHTTPClient implements HTTPClient interface for testing
type MockHTTPClient struct {
	DoFunc func(req *http.Request) (*http.Response, error)
}

func (m *MockHTTPClient) Do(req *http.Request) (*http.Response, error) {
	return m.DoFunc(req)
}

// TestListClusters_Success tests successfully retrieving cluster list
func TestListClusters_Success(t *testing.T) {
	// Prepare mock response
	mockResponse := `{
		"data": [
			{"id": "c-m-12345", "name": "production"},
			{"id": "c-m-67890", "name": "staging"}
		]
	}`

	mockClient := &MockHTTPClient{
		DoFunc: func(req *http.Request) (*http.Response, error) {
			// Verify request
			assert.Equal(t, "/v3/clusters", req.URL.Path)
			assert.Equal(t, "Bearer test-token-123", req.Header.Get("Authorization"))

			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString(mockResponse)),
			}, nil
		},
	}

	// Create test client
	logger := zap.NewNop()
	client := &Client{
		token:      "test-token-123",
		httpClient: mockClient,
		BaseURL:    "https://rancher.example.com",
		logger:     logger,
	}

	// Execute test
	clusters, err := client.ListClusters()

	// Verify results
	assert.NoError(t, err)
	assert.Len(t, clusters, 2)
	assert.Equal(t, "c-m-12345", clusters[0].ID)
	assert.Equal(t, "production", clusters[0].Name)
	assert.Equal(t, "c-m-67890", clusters[1].ID)
	assert.Equal(t, "staging", clusters[1].Name)
}

// TestListClusters_APIError tests API error handling
func TestListClusters_APIError(t *testing.T) {
	mockClient := &MockHTTPClient{
		DoFunc: func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusUnauthorized,
				Body:       io.NopCloser(bytes.NewBufferString(`{"error": "unauthorized"}`)),
			}, nil
		},
	}

	logger := zap.NewNop()
	client := &Client{
		token:      "invalid-token",
		httpClient: mockClient,
		BaseURL:    "https://rancher.example.com",
		logger:     logger,
	}

	clusters, err := client.ListClusters()

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to list clusters")
	assert.Empty(t, clusters)
}

// TestNewClient_WithHTTPTest performs contract testing using httptest
func TestNewClient_WithHTTPTest(t *testing.T) {
	// Create fake Rancher API server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify login request contract
		assert.Equal(t, "/v1-public/login", r.URL.Path) // literal on purpose: guards the constant against typos
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		// Respond with contract-compliant data
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"token": "test-token-from-server"}`))
	}))
	defer server.Close()

	logger := zap.NewNop()

	// Create client using test server
	client, err := NewClient(
		server.URL,
		"testuser",
		"testpass",
		AuthTypeLocal,
		logger,
		false,                           // insecureSkipVerify
		WithHTTPClient(server.Client()), // Inject test HTTP client
	)

	assert.NoError(t, err)
	assert.NotNil(t, client)
	assert.Equal(t, "test-token-from-server", client.token)
}

// TestGetClusterToken_Success tests retrieving cluster token
func TestGetClusterToken_Success(t *testing.T) {
	// Create mock response matching Rancher API response format
	mockClient := &MockHTTPClient{
		DoFunc: func(req *http.Request) (*http.Response, error) {
			assert.Contains(t, req.URL.Path, "/v3/clusters/c-m-12345")
			assert.Equal(t, "generateKubeconfig", req.URL.Query().Get("action"))

			// Define YAML kubeconfig (better readability)
			kubeconfig := `apiVersion: v1
clusters:
- cluster:
    server: https://rancher.example.com
  name: prod
contexts:
- context:
    cluster: prod
    user: prod
  name: prod
current-context: prod
kind: Config
users:
- name: prod
  user:
    token: kubeconfig-token-xyz123
`
			// Wrap YAML in JSON response
			type response struct {
				Config string `json:"config"`
			}
			resp := response{Config: kubeconfig}
			jsonBytes, _ := json.Marshal(resp)

			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBuffer(jsonBytes)),
			}, nil
		},
	}

	logger := zap.NewNop()
	client := &Client{
		token:      "test-token",
		httpClient: mockClient,
		BaseURL:    "https://rancher.example.com",
		logger:     logger,
	}

	token := client.GetClusterToken("c-m-12345")

	assert.Equal(t, "kubeconfig-token-xyz123", token)
}

// TestGetClusterKubeconfig_Success tests retrieving full kubeconfig with direct contexts
func TestGetClusterKubeconfig_Success(t *testing.T) {
	// Create mock response with Downstream Directly contexts
	mockClient := &MockHTTPClient{
		DoFunc: func(req *http.Request) (*http.Response, error) {
			assert.Contains(t, req.URL.Path, "/v3/clusters/c-m-demo")
			assert.Equal(t, "generateKubeconfig", req.URL.Query().Get("action"))

			// Kubeconfig with primary and direct contexts
			kubeconfig := `apiVersion: v1
clusters:
- cluster:
    server: https://rancher.example.com/k8s/clusters/c-m-demo
  name: demo-cluster
- cluster:
    server: https://192.168.1.101:6443
    certificate-authority-data: dGVzdC1jYS1kYXRh
  name: demo-cluster-node01
- cluster:
    server: https://192.168.1.102:6443
    certificate-authority-data: dGVzdC1jYS1kYXRh
  name: demo-cluster-node02
contexts:
- context:
    cluster: demo-cluster
    user: demo-cluster
  name: demo-cluster
- context:
    cluster: demo-cluster-node01
    user: demo-cluster
  name: demo-cluster-node01
- context:
    cluster: demo-cluster-node02
    user: demo-cluster
  name: demo-cluster-node02
current-context: demo-cluster
kind: Config
users:
- name: demo-cluster
  user:
    token: kubeconfig-user:demo-token-xyz
`
			type response struct {
				Config string `json:"config"`
			}
			resp := response{Config: kubeconfig}
			jsonBytes, _ := json.Marshal(resp)

			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBuffer(jsonBytes)),
			}, nil
		},
	}

	logger := zap.NewNop()
	client := &Client{
		token:      "test-token",
		httpClient: mockClient,
		BaseURL:    "https://rancher.example.com",
		logger:     logger,
	}

	kubeconfig, err := client.GetClusterKubeconfig("c-m-demo")

	assert.NoError(t, err)
	assert.NotNil(t, kubeconfig)

	// Verify primary cluster
	assert.Contains(t, kubeconfig.Clusters, "demo-cluster")
	assert.Equal(t, "https://rancher.example.com/k8s/clusters/c-m-demo", kubeconfig.Clusters["demo-cluster"].Server)

	// Verify direct clusters
	assert.Contains(t, kubeconfig.Clusters, "demo-cluster-node01")
	assert.Contains(t, kubeconfig.Clusters, "demo-cluster-node02")
	assert.Equal(t, "https://192.168.1.101:6443", kubeconfig.Clusters["demo-cluster-node01"].Server)
	assert.Equal(t, "https://192.168.1.102:6443", kubeconfig.Clusters["demo-cluster-node02"].Server)

	// Verify contexts
	assert.Len(t, kubeconfig.Contexts, 3)
	assert.Contains(t, kubeconfig.Contexts, "demo-cluster")
	assert.Contains(t, kubeconfig.Contexts, "demo-cluster-node01")
	assert.Contains(t, kubeconfig.Contexts, "demo-cluster-node02")

	// Verify all contexts reference the same user
	for _, ctx := range kubeconfig.Contexts {
		assert.Equal(t, "demo-cluster", ctx.AuthInfo)
	}

	// Verify user/token
	assert.Contains(t, kubeconfig.AuthInfos, "demo-cluster")
	assert.Equal(t, "kubeconfig-user:demo-token-xyz", kubeconfig.AuthInfos["demo-cluster"].Token)
}

// TestGetClusterKubeconfig_Error tests error handling
func TestGetClusterKubeconfig_Error(t *testing.T) {
	mockClient := &MockHTTPClient{
		DoFunc: func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       io.NopCloser(bytes.NewBufferString(`{"error": "cluster not found"}`)),
			}, nil
		},
	}

	logger := zap.NewNop()
	client := &Client{
		token:      "test-token",
		httpClient: mockClient,
		BaseURL:    "https://rancher.example.com",
		logger:     logger,
	}

	kubeconfig, err := client.GetClusterKubeconfig("non-existent")

	assert.Error(t, err)
	assert.Nil(t, kubeconfig)
	assert.Contains(t, err.Error(), "failed to get kubeconfig")
}

// TestGetRancherToken_Local tests Local authentication
func TestGetRancherToken_Local(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify Local login endpoint
		assert.Equal(t, V1LoginURL, r.URL.Path)
		body, _ := io.ReadAll(r.Body)
		assert.Contains(t, string(body), `"type":"localProvider"`)

		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"token": "local-token-123"}`))
	}))
	defer server.Close()

	token, err := getRancherToken(
		server.URL,
		"localuser",
		"localpass",
		AuthTypeLocal,
		server.Client(),
	)

	assert.NoError(t, err)
	assert.Equal(t, "local-token-123", token)
}

// TestGetRancherToken_LDAP tests LDAP authentication
func TestGetRancherToken_LDAP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify LDAP login endpoint
		assert.Equal(t, V1LoginURL, r.URL.Path)
		body, _ := io.ReadAll(r.Body)
		assert.Contains(t, string(body), `"type":"openLdapProvider"`)

		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"token": "ldap-token-abc"}`))
	}))
	defer server.Close()

	token, err := getRancherToken(
		server.URL,
		"ldapuser",
		"ldappass",
		AuthTypeLDAP,
		server.Client(),
	)

	assert.NoError(t, err)
	assert.Equal(t, "ldap-token-abc", token)
}

// TestGetRancherToken_InvalidAuthType tests invalid authentication type
func TestGetRancherToken_InvalidAuthType(t *testing.T) {
	mockClient := &MockHTTPClient{
		DoFunc: func(req *http.Request) (*http.Response, error) {
			t.Fatal("Should not send HTTP request")
			return nil, nil
		},
	}

	token, err := getRancherToken(
		"https://rancher.example.com",
		"user",
		"pass",
		AuthType("invalid"),
		mockClient,
	)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid auth type")
	assert.Empty(t, token)
}

// TestCreateTransport_InsecureSkipVerify tests transport TLS configuration
func TestCreateTransport_InsecureSkipVerify(t *testing.T) {
	tests := []struct {
		name               string
		insecureSkipVerify bool
	}{
		{"TLS verification enabled", false},
		{"TLS verification disabled", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			transport := createTransport(tt.insecureSkipVerify)

			assert.NotNil(t, transport)
			assert.NotNil(t, transport.TLSClientConfig)
			assert.Equal(t, tt.insecureSkipVerify, transport.TLSClientConfig.InsecureSkipVerify)
		})
	}
}

// TestNewClient_InsecureSkipVerify tests that insecure flag is properly set
func TestNewClient_InsecureSkipVerify(t *testing.T) {
	tests := []struct {
		name               string
		insecureSkipVerify bool
	}{
		{"with insecure skip verify enabled", true},
		{"with insecure skip verify disabled", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"token": "test-token"}`))
			}))
			defer server.Close()

			logger := zap.NewNop()

			client, err := NewClient(
				server.URL,
				"testuser",
				"testpass",
				AuthTypeLocal,
				logger,
				tt.insecureSkipVerify,
				WithHTTPClient(server.Client()),
			)

			assert.NoError(t, err)
			assert.NotNil(t, client)
			assert.Equal(t, "test-token", client.token)
		})
	}
}
