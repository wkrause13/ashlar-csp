package api

import "testing"

func TestDesiredRoleForLogin_BootstrapWilliamAdmin(t *testing.T) {
	role, needsUpdate := desiredRoleForLogin("william.krause@solo.io", "pending")
	if role != "admin" || !needsUpdate {
		t.Fatalf("role=%q needsUpdate=%v; want admin,true", role, needsUpdate)
	}

	role, needsUpdate = desiredRoleForLogin("WILLIAM.KRAUSE@SOLO.IO", "user")
	if role != "admin" || !needsUpdate {
		t.Fatalf("role=%q needsUpdate=%v; want admin,true", role, needsUpdate)
	}

	role, needsUpdate = desiredRoleForLogin("william.krause@solo.io", "admin")
	if role != "admin" || needsUpdate {
		t.Fatalf("role=%q needsUpdate=%v; want admin,false", role, needsUpdate)
	}
}
