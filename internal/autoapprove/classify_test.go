package autoapprove

import "testing"

func TestClassifyLine(t *testing.T) {
	cases := []struct {
		name string
		line string
		want LineKind
	}{
		{"hunk header", "@@ -33,4 +33,4 @@ labels:", LineContext},
		{"context line", "     newName: 000000000000.dkr.ecr.eu-west-1.amazonaws.com/x", LineContext},
		{"empty line", "", LineContext},
		{"no newline marker", "\\ No newline at end of file", LineContext},
		{"file header minus", "--- a/kustomization.yaml", LineContext},
		{"file header plus", "+++ b/kustomization.yaml", LineContext},
		{"added tag", "+    newTag: global-dev-8252-5fb12ce", LineTag},
		{"removed tag", "-    newTag: global-dev-8208-4584ebf", LineTag},
		{"added comment", "+    # develop HEAD, the current merge", LineComment},
		{"removed comment", "-    # an explanatory note about the change", LineComment},
		{"bare comment hash", "+  #", LineComment},
		{"configmap value", "+  CALL_BRIEF_ENABLED: \"false\"", LineOther},
		{"newName change", "+    newName: some.registry/other-image", LineOther},
		{"image change", "+    image: nginx:1.2.3", LineOther},
		{"tag with no value", "+    newTag:", LineOther},
		{"tag with trailing junk", "+    newTag: abc def", LineOther},
		{"resources entry", "+  - ../../base", LineOther},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ClassifyLine(tc.line); got != tc.want {
				t.Fatalf("ClassifyLine(%q) = %v, want %v", tc.line, got, tc.want)
			}
		})
	}
}

func TestClassifyPatchCountsTagsAndOther(t *testing.T) {
	patch := "@@ -33,4 +33,4 @@ labels:\n" +
		" images:\n" +
		"-    newTag: global-prod-8230-153d051\n" +
		"+    newTag: global-prod-8251-f13f106\n"
	tags, other := ClassifyPatch(patch)
	if tags != 2 || other != 0 {
		t.Fatalf("got tags=%d other=%d, want tags=2 other=0", tags, other)
	}
}

func TestClassifyPatchFlagsConfigmapChange(t *testing.T) {
	patch := "@@ -201,14 +201,15 @@ data:\n" +
		"   # a feature flag note.\n" +
		"-  # OFF, and it must stay off until the credential exists.\n" +
		"-  CALL_BRIEF_ENABLED: \"false\"\n" +
		"+  # ON in dev. The secret landed and reports SecretSynced.\n" +
		"+  CALL_BRIEF_ENABLED: \"true\"\n"
	tags, other := ClassifyPatch(patch)
	if tags != 0 || other != 2 {
		t.Fatalf("got tags=%d other=%d, want tags=0 other=2", tags, other)
	}
}
