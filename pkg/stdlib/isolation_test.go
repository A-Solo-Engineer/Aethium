package stdlib

import (
    "testing"

    "aethium/pkg/sandbox"
)

// TestLegacySetSandboxClonesPolicy proves that SetSandbox takes a defensive
// copy: mutating the caller's sandbox afterwards must not change the global
// authorization state, otherwise one engine could silently widen another's
// permissions by holding a reference to the sandbox it passed in.
func TestLegacySetSandboxClonesPolicy(t *testing.T) {
    defer SetSandbox(nil)

    src := sandbox.NewSandbox(&sandbox.SecurityPolicy{
        AllowSubprocess: false,
        AllowNetwork:    false,
        AllowFilesystem: false,
        AllowEnv:        false,
    })
    SetSandbox(src)

    // Mutate the caller's copy after handing it over.
    src.Policy.AllowSubprocess = true
    src.Policy.AllowNetwork = true
    src.Policy.AllowFilesystem = true
    src.Policy.AllowEnv = true

    if err := CheckSubprocessAllowed(); err == nil {
        t.Error("subprocess permission leaked from caller's sandbox into global state")
    }
    if err := CheckNetworkAllowed(); err == nil {
        t.Error("network permission leaked from caller's sandbox into global state")
    }
    if err := CheckFilesystemAllowed(); err == nil {
        t.Error("filesystem permission leaked from caller's sandbox into global state")
    }
}

// TestLegacySettersDoNotAffectPerEngineSandbox proves that the deprecated
// global setters cannot modify a sandbox owned by an independently configured
// engine. Per-engine execution must be immune to global mutation.
func TestLegacySettersDoNotAffectPerEngineSandbox(t *testing.T) {
    defer SetSandbox(nil)

    // An engine configured to deny everything.
    engineSandbox := sandbox.NewSandbox(&sandbox.SecurityPolicy{
        AllowSubprocess: false,
        AllowNetwork:    false,
        AllowFilesystem: false,
        AllowEnv:        false,
    })

    // A different engine (or a careless embedder) flips the legacy globals on.
    SetSandboxPolicy(true, true, true, true)

    if err := engineSandbox.CheckSubprocess(); err == nil {
        t.Error("legacy SetSandboxPolicy widened an independent engine's subprocess policy")
    }
    if err := engineSandbox.CheckNetwork("*"); err == nil {
        t.Error("legacy SetSandboxPolicy widened an independent engine's network policy")
    }
    if err := engineSandbox.CheckFileWrite("/tmp/x"); err == nil {
        t.Error("legacy SetSandboxPolicy widened an independent engine's filesystem policy")
    }
}

// TestTwoEnginesKeepIndependentPolicies proves that two sandboxes created with
// different policies never observe each other's grants.
func TestTwoEnginesKeepIndependentPolicies(t *testing.T) {
    permissive := sandbox.NewSandbox(&sandbox.SecurityPolicy{
        AllowSubprocess: true,
        AllowNetwork:    true,
        AllowFilesystem: true,
        AllowEnv:        true,
    })
    restrictive := sandbox.NewSandbox(&sandbox.SecurityPolicy{
        AllowSubprocess: false,
        AllowNetwork:    false,
        AllowFilesystem: false,
        AllowEnv:        false,
    })

    if err := permissive.CheckSubprocess(); err != nil {
        t.Fatalf("permissive sandbox should allow subprocess: %v", err)
    }
    if err := restrictive.CheckSubprocess(); err == nil {
        t.Error("restrictive sandbox inherited subprocess permission from permissive sandbox")
    }
    if err := restrictive.CheckNetwork("*"); err == nil {
        t.Error("restrictive sandbox inherited network permission from permissive sandbox")
    }
    if err := restrictive.CheckFileWrite("/tmp/x"); err == nil {
        t.Error("restrictive sandbox inherited filesystem permission from permissive sandbox")
    }
}

// TestDefaultDenyWhenNoSandboxConfigured proves the zero-configuration default
// is deny: with no sandbox and no legacy opt-in, every capability is refused.
func TestDefaultDenyWhenNoSandboxConfigured(t *testing.T) {
    SetSandbox(nil)
    SetSandboxPolicy(false, false, false, false)

    if err := CheckSubprocessAllowed(); err == nil {
        t.Error("subprocess allowed by default; expected deny")
    }
    if err := CheckNetworkAllowed(); err == nil {
        t.Error("network allowed by default; expected deny")
    }
    if err := CheckFilesystemAllowed(); err == nil {
        t.Error("filesystem allowed by default; expected deny")
    }
}
