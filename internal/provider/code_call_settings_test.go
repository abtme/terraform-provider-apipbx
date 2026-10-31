package provider

import (
	"context"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/abtme/terraform-provider-apipbx/internal/client"
)

func TestCodeCallSettingsRoundTrip(t *testing.T) {
	var m codeCallSettingsModel
	m.set(client.CodeCallSettings{Extensions: []client.CodeCallExtension{{TenantID: 2, Extension: "1099", Announcement: 7}}, PerHour: 20, PerNumber: 3, Available: true})
	if m.ID.ValueString() != "code-calls" || m.PerHour.ValueInt64() != 20 || !m.Available.ValueBool() || len(m.Extensions.Elements()) != 1 {
		t.Fatalf("%+v", m)
	}
	// A limit left out keeps the server's; the list is sent as configured.
	m.PerNumber = types.Int64Unknown()
	got, err := m.settings(context.Background(), client.CodeCallSettings{PerHour: 5, PerNumber: 2})
	if err != nil {
		t.Fatal(err)
	}
	want := client.CodeCallSettings{Extensions: []client.CodeCallExtension{{TenantID: 2, Extension: "1099", Announcement: 7}}, PerHour: 20, PerNumber: 2}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	// None: an empty list (code calls off), never null.
	m.set(client.CodeCallSettings{PerHour: 20, PerNumber: 3})
	if m.Extensions.IsNull() || len(m.Extensions.Elements()) != 0 {
		t.Fatalf("empty list %v", m.Extensions)
	}
	if got, _ := m.settings(context.Background(), client.CodeCallSettings{}); got.Extensions == nil {
		t.Fatal("an empty list is sent as null")
	}
}
