package fieldmgr

import (
	"context"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

func TestAvailableAndWorkloadFields(t *testing.T) {
	ok, why := New().Available(context.Background(), &source.Env{})
	if ok || why == "" {
		t.Fatalf("%v %q", ok, why)
	}
	at := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	wrote := at.Add(-10 * time.Minute)
	dep := &metav1.PartialObjectMetadata{
		TypeMeta: metav1.TypeMeta{APIVersion: "apps/v1", Kind: "Deployment"},
		ObjectMeta: metav1.ObjectMeta{
			Name: "checkout", Namespace: "shop",
			ManagedFields: []metav1.ManagedFieldsEntry{{
				Manager: "kubectl", Operation: metav1.ManagedFieldsOperationUpdate, APIVersion: "apps/v1",
				Time: timePtr(wrote), FieldsType: "FieldsV1",
				FieldsV1: &metav1.FieldsV1{Raw: []byte(`{"f:spec":{"f:replicas":{}}}`)},
			}},
		},
	}
	clients := kube.NewFake("shop", kube.Bundle{Metadata: []runtime.Object{dep}})
	ok, why = New().Available(context.Background(), &source.Env{Clients: clients})
	if !ok || why != "" {
		t.Fatalf("%v %q", ok, why)
	}
	subj := &subject.Subject{Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"}}
	ev, err := New().Collect(context.Background(), &source.Env{Clients: clients}, subj, model.NewWindow(at, time.Hour, time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 1 || ev[0].Detail("manager") != "kubectl" {
		t.Fatalf("%#v", ev)
	}
}
