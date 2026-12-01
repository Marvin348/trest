package kubernetes

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	clienttesting "k8s.io/client-go/testing"
)

func TestCheckPodProblems(t *testing.T) {
	for _, tt := range []struct {
		name        string
		state       *corev1.ContainerState
		eventReason string
		want        *PodProblem
	}{
		{name: "pod without container statuses or events"},
		{
			name:  "running container",
			state: &corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
		},
		{
			name: "container still starting",
			state: &corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
				Reason: "ContainerCreating",
			}},
		},
		{
			name: "image pull backoff",
			state: &corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
				Reason: "ImagePullBackOff", Message: "image unavailable",
			}},
			want: &PodProblem{PodName: "pod", Reason: "ImagePullBackOff", Message: "image unavailable"},
		},
		{
			name: "image pull error",
			state: &corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
				Reason: "ErrImagePull", Message: "image not found",
			}},
			want: &PodProblem{PodName: "pod", Reason: "ErrImagePull", Message: "image not found"},
		},
		{
			name:        "failed scheduling without container statuses",
			eventReason: "FailedScheduling",
			want:        &PodProblem{PodName: "pod", Reason: "FailedScheduling", Message: "insufficient memory"},
		},
		{
			name:        "failed scheduling with waiting container",
			eventReason: "FailedScheduling",
			state: &corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
				Reason: "ContainerCreating",
			}},
			want: &PodProblem{PodName: "pod", Reason: "FailedScheduling", Message: "insufficient memory"},
		},
		{
			name:        "unrelated event is ignored",
			eventReason: "Scheduled",
			state: &corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
				Reason: "ContainerCreating",
			}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Name: "pod", Namespace: "default", UID: "pod-uid",
					Labels: map[string]string{"deployment-id": "test"},
				},
			}
			if tt.state != nil {
				pod.Status.ContainerStatuses = []corev1.ContainerStatus{{
					Name: "application", State: *tt.state,
				}}
			}

			otherPod := pod.DeepCopy()
			otherPod.Name = "other-pod"
			otherPod.Labels["deployment-id"] = "other"
			otherPod.Status.ContainerStatuses = []corev1.ContainerStatus{{
				State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
					Reason: "ErrImagePull", Message: "unrelated failure",
				}},
			}}

			client := fake.NewSimpleClientset(pod, otherPod)
			client.PrependReactor("list", "events", func(action clienttesting.Action) (bool, runtime.Object, error) {
				require.Equal(t, "default", action.GetNamespace())
				require.Equal(t, "involvedObject.uid=pod-uid", action.(clienttesting.ListAction).GetListRestrictions().Fields.String())

				events := &corev1.EventList{}
				if tt.eventReason != "" {
					events.Items = []corev1.Event{{
						InvolvedObject: corev1.ObjectReference{UID: pod.UID},
						Reason:         tt.eventReason,
						Message:        "insufficient memory",
					}}
				}
				return true, events, nil
			})

			executor := NewExecutor(client, "default", nil)
			
			deployment := &appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"deployment-id": "test"}},
			}
			problem, err := executor.checkPodProblems(context.Background(), deployment)

			require.NoError(t, err)
			require.Equal(t, tt.want, problem)
		})
	}
}

func TestCheckPodProblemsReturnsListErrors(t *testing.T) {
	for _, resource := range []string{"pods", "events"} {
		t.Run(resource, func(t *testing.T) {
			client := fake.NewSimpleClientset(&corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Name: "pod", Namespace: "default", UID: "pod-uid",
					Labels: map[string]string{"deployment-id": "test"},
				},
				Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{
					State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
						Reason: "ContainerCreating",
					}},
				}}},
			})
			listErr := errors.New("kubernetes API unavailable")
			client.PrependReactor("list", resource, func(clienttesting.Action) (bool, runtime.Object, error) {
				return true, nil, listErr
			})

			executor := NewExecutor(client, "default", nil)
			deployment := &appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"deployment-id": "test"}},
			}
			problem, err := executor.checkPodProblems(context.Background(), deployment)

			require.Nil(t, problem)
			require.ErrorIs(t, err, listErr)
			if resource == "pods" {
				require.ErrorContains(t, err, "list deployment pods")
			} else {
				require.ErrorContains(t, err, "list pod events")
			}
		})
	}
}
