package kubernetes

import (
	"context"
	"encoding/base64"
	"testing"
	"time"
	"uuid"

	platformcrypto "github.com/Marvin348/deployment-service/internal/platform/crypto"
	"github.com/Marvin348/trest/packages/secretcrypto"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestPrepareEnvironment(t *testing.T) {
	applicationID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	key := []byte("0123456789abcdef0123456789abcdef")
	t.Setenv("DEPLOYMENT_ENCRYPTION_KEYS", `{"test-key":"`+base64.StdEncoding.EncodeToString(key)+`"}`)
	provider, err := platformcrypto.NewEnvironmentKeyProvider()
	require.NoError(t, err)

	associatedData := []byte("36:11111111-1111-4111-8111-1111111111115:TOKEN")
	encrypted, err := secretcrypto.Encrypt("secret", key, "test-key", associatedData)
	require.NoError(t, err)

	// This value was stored by the original version 1 implementation.
	legacy := secretcrypto.EncryptedValue{
		Version:    1,
		KeyID:      "test-key",
		Nonce:      "eTGc0ZyqaTXmxh2c",
		Ciphertext: "c1sDbN+VkL6KyL9BSEPsiSqJoc8dCQ==",
	}
	for _, tc := range []struct {
		name          string
		value         secretcrypto.EncryptedValue
		applicationID uuid.UUID
		variableName  string
		wantError     bool
	}{
		{"version 1", legacy, applicationID, "TOKEN", false},
		{"version 2", encrypted, applicationID, "TOKEN", false},
		{"wrong application", encrypted, uuid.New(), "TOKEN", true},
		{"wrong variable", encrypted, applicationID, "OTHER_TOKEN", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values, err := prepareEnvironment(
				map[string]secretcrypto.EncryptedValue{tc.variableName: tc.value},
				provider,
				tc.applicationID,
			)
			if tc.wantError {
				require.Error(t, err)
				require.Nil(t, values)
				return
			}
			require.NoError(t, err)
			require.Equal(t, map[string][]byte{"TOKEN": []byte("secret")}, values)
		})
	}
}

func TestWaitForDeploymentReadyStopsWhenContextEnds(t *testing.T) {
	for _, withProblem := range []bool{false, true} {
		t.Run(map[bool]string{false: "without pod problem", true: "with pod problem"}[withProblem], func(t *testing.T) {
			client := fake.NewSimpleClientset(&appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment", Namespace: "default",
					Labels: map[string]string{"deployment-id": "test"},
				},
			})

			if withProblem {
				_, err := client.CoreV1().Pods("default").Create(context.Background(), &corev1.Pod{
					ObjectMeta: metav1.ObjectMeta{
						Name: "pod", Labels: map[string]string{"deployment-id": "test"},
					},
					Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{
						State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
							Reason: "ImagePullBackOff", Message: "image unavailable",
						}},
					}}},
				}, metav1.CreateOptions{})
				require.NoError(t, err)
			}

			executor := NewExecutor(client, "default", nil)
			ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
			defer cancel()
			err := executor.waitForDeploymentReady(ctx, "deployment", 1)
			require.ErrorIs(t, err, context.DeadlineExceeded)
			if withProblem {
				require.ErrorContains(t, err, "ImagePullBackOff")
			}
		})
	}
}
