package main

import (
	"context"
	"errors"
	"testing"

	authorizationv1 "k8s.io/api/authorization/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

// reviewingClient answers SelfSubjectAccessReviews from allowed, keyed by
// "verb resource.group".
func reviewingClient(allowed map[string]bool, err error) client.Client {
	return fake.NewClientBuilder().WithScheme(scheme.Scheme).WithInterceptorFuncs(interceptor.Funcs{
		Create: func(_ context.Context, _ client.WithWatch, obj client.Object, _ ...client.CreateOption) error {
			if err != nil {
				return err
			}
			review := obj.(*authorizationv1.SelfSubjectAccessReview)
			attrs := review.Spec.ResourceAttributes
			if attrs.Namespace != "" {
				return errors.New("expected a cluster-wide review")
			}
			review.Status.Allowed = allowed[attrs.Verb+" "+attrs.Resource+"."+attrs.Group]
			return nil
		},
	}).Build()
}

func bucketMapping() *meta.RESTMapping {
	return &meta.RESTMapping{
		Resource:         schema.GroupVersionResource{Group: "s3.aws.upbound.io", Version: "v1beta1", Resource: "buckets"},
		GroupVersionKind: schema.GroupVersionKind{Group: "s3.aws.upbound.io", Version: "v1beta1", Kind: "Bucket"},
	}
}

func TestCanListAndWatchNeedsBothVerbs(t *testing.T) {
	tests := map[string]struct {
		allowed map[string]bool
		want    bool
	}{
		"both":       {allowed: map[string]bool{"list buckets.s3.aws.upbound.io": true, "watch buckets.s3.aws.upbound.io": true}, want: true},
		"list only":  {allowed: map[string]bool{"list buckets.s3.aws.upbound.io": true}, want: false},
		"watch only": {allowed: map[string]bool{"watch buckets.s3.aws.upbound.io": true}, want: false},
		"neither":    {allowed: map[string]bool{}, want: false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := canListAndWatch(context.Background(), reviewingClient(tt.allowed, nil), bucketMapping())
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("canListAndWatch = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCanListAndWatchReturnsReviewErrors(t *testing.T) {
	if _, err := canListAndWatch(context.Background(), reviewingClient(nil, errors.New("forbidden")), bucketMapping()); err == nil {
		t.Error("expected the review error to be returned")
	}
}
