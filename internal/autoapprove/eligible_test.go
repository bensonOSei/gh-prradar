package autoapprove

import "testing"

func openPR() PR {
	return PR{ID: 1, Repo: Repo, Number: 4495, HeadSHA: "a1b2c3d", State: "open"}
}

func tagFile(name string) File {
	return File{
		Filename: name,
		Status:   "modified",
		Patch: "@@ -33,4 +33,4 @@ labels:\n" +
			" images:\n" +
			"-    newTag: global-prod-8230-153d051\n" +
			"+    newTag: global-prod-8251-f13f106\n",
	}
}

func TestEligibleAcceptsSingleTagBump(t *testing.T) {
	ok, reason := Eligible(openPR(), []File{
		tagFile("applications/service-a/kustomize/overlays/global/dev/kustomization.yaml"),
	})
	if !ok {
		t.Fatalf("want eligible, got skip: %s", reason)
	}
}

func TestEligibleAcceptsMultiServiceProdRelease(t *testing.T) {
	// Real shape of PR 4496: three prod overlays, one tag bump each.
	ok, reason := Eligible(openPR(), []File{
		tagFile("applications/service-b/kustomize/overlays/global/prod/kustomization.yaml"),
		tagFile("applications/service-a/kustomize/overlays/global/prod/kustomization.yaml"),
		tagFile("applications/service-c/kustomize/overlays/global/prod/kustomization.yaml"),
	})
	if !ok {
		t.Fatalf("want eligible, got skip: %s", reason)
	}
}

func TestEligibleAcceptsTagBumpWithRewrittenComments(t *testing.T) {
	// Real shape of PR 4501: the bump arrives with rewritten release prose.
	f := File{
		Filename: "applications/service-d/kustomize/overlays/global/dev/kustomization.yaml",
		Status:   "modified",
		Patch: "@@ -31,39 +31,62 @@ labels:\n" +
			" images:\n" +
			"-    # develop HEAD, an earlier merge.\n" +
			"-    #\n" +
			"+    # develop HEAD, the current merge.\n" +
			"+    #\n" +
			"+    # a behaviour note that came with the bump.\n" +
			"-    newTag: global-dev-8226-57217b8\n" +
			"+    newTag: global-dev-8320-0b2d2e3\n",
	}
	ok, reason := Eligible(openPR(), []File{f})
	if !ok {
		t.Fatalf("want eligible, got skip: %s", reason)
	}
}

func TestEligibleRejects(t *testing.T) {
	cases := []struct {
		name  string
		pr    PR
		files []File
	}{
		{
			name:  "wrong repo",
			pr:    PR{ID: 1, Repo: "FidoMoney/other-team-gitops", Number: 1, HeadSHA: "a", State: "open"},
			files: []File{tagFile("overlays/dev/kustomization.yaml")},
		},
		{
			name:  "draft",
			pr:    PR{ID: 1, Repo: Repo, Number: 1, HeadSHA: "a", State: "open", IsDraft: true},
			files: []File{tagFile("overlays/dev/kustomization.yaml")},
		},
		{
			name:  "closed",
			pr:    PR{ID: 1, Repo: Repo, Number: 1, HeadSHA: "a", State: "closed"},
			files: []File{tagFile("overlays/dev/kustomization.yaml")},
		},
		{
			name:  "no files",
			pr:    openPR(),
			files: nil,
		},
		{
			name: "non-kustomization file present",
			pr:   openPR(),
			files: []File{
				tagFile("overlays/dev/kustomization.yaml"),
				{Filename: "overlays/dev/patches/configmap.yaml", Status: "modified",
					Patch: "@@ -1,1 +1,1 @@\n-  CALL_BRIEF_ENABLED: \"false\"\n+  CALL_BRIEF_ENABLED: \"true\"\n"},
			},
		},
		{
			name: "file added not modified",
			pr:   openPR(),
			files: []File{{Filename: "overlays/dev/kustomization.yaml", Status: "added",
				Patch: "@@ -0,0 +1,1 @@\n+    newTag: global-dev-1-abc\n"}},
		},
		{
			name: "file renamed to kustomization.yaml",
			pr:   openPR(),
			files: []File{{Filename: "overlays/dev/kustomization.yaml", Status: "renamed",
				Patch: "@@ -1,1 +1,1 @@\n-    newTag: a\n+    newTag: b\n"}},
		},
		{
			name:  "truncated diff has no patch",
			pr:    openPR(),
			files: []File{{Filename: "overlays/dev/kustomization.yaml", Status: "modified", Patch: ""}},
		},
		{
			name: "newName changed alongside tag",
			pr:   openPR(),
			files: []File{{Filename: "overlays/dev/kustomization.yaml", Status: "modified",
				Patch: "@@ -1,2 +1,2 @@\n-    newName: old.registry/img\n+    newName: new.registry/img\n" +
					"-    newTag: a1\n+    newTag: b2\n"}},
		},
		{
			name: "comments only, no tag bump",
			pr:   openPR(),
			files: []File{{Filename: "overlays/dev/kustomization.yaml", Status: "modified",
				Patch: "@@ -1,1 +1,1 @@\n-    # old note\n+    # new note\n"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok, reason := Eligible(tc.pr, tc.files)
			if ok {
				t.Fatalf("want skip, got eligible")
			}
			if reason == "" {
				t.Fatalf("skip must carry a reason")
			}
		})
	}
}
