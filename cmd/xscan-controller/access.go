package main

import (
	"context"

	authorizationv1 "k8s.io/api/authorization/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// canListAndWatch asks the API server, with a SelfSubjectAccessReview per
// verb, whether the controller may list and watch mapping's resource in
// every namespace. A watch the controller has no permission for never
// syncs, and controller-runtime then stops the whole manager, so the
// Watcher checks first and reports the kind instead. Every authenticated
// identity may create SelfSubjectAccessReviews (the default
// system:basic-user binding), so this needs no extra RBAC.
func canListAndWatch(ctx context.Context, c client.Client, mapping *meta.RESTMapping) (bool, error) {
	for _, verb := range []string{"list", "watch"} {
		review := &authorizationv1.SelfSubjectAccessReview{
			Spec: authorizationv1.SelfSubjectAccessReviewSpec{
				ResourceAttributes: &authorizationv1.ResourceAttributes{
					Verb:     verb,
					Group:    mapping.Resource.Group,
					Resource: mapping.Resource.Resource,
				},
			},
		}
		if err := c.Create(ctx, review); err != nil {
			return false, err
		}
		if !review.Status.Allowed {
			return false, nil
		}
	}
	return true, nil
}
