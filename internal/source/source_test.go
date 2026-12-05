package source

import (
	"context"
	"errors"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/gaurangomkar/kubesince/internal/kube"
)

func TestEnvWarnAndNamespace(t *testing.T) {
	var env *Env
	env.Warn("ignored")
	if env.Warnings() != nil || env.Namespace() != "default" {
		t.Fatal("nil env")
	}
	env = &Env{}
	env.Warn("")
	env.Warn("helm: skipped")
	if len(env.Warnings()) != 1 || env.Namespace() != "default" {
		t.Fatalf("%v %s", env.Warnings(), env.Namespace())
	}
	env.Clients = &kube.Clients{Namespace: "shop"}
	if env.Namespace() != "shop" {
		t.Fatal(env.Namespace())
	}
}

func TestSoft(t *testing.T) {
	if Soft(nil) {
		t.Fatal("nil")
	}
	if !Soft(apierrors.NewNotFound(schema.GroupResource{Resource: "applications"}, "checkout")) {
		t.Fatal("not found")
	}
	if !Soft(apierrors.NewForbidden(schema.GroupResource{Resource: "secrets"}, "x", errors.New("no"))) {
		t.Fatal("forbidden")
	}
	if Soft(errors.New("connection refused")) {
		t.Fatal("hard error")
	}
	_ = metav1.NamespaceAll
	_ = context.Background()
}
