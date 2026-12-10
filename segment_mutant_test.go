package dsess

import (
	"encoding/hex"
	"testing"
)

func TestShouldMatchLeafDigestWhenLineMatchesPinnedVector_FR007(t *testing.T) {
	leafDigest := hashSealedCellLine([]byte("{\"id\":\"leaf-cell\",\"seq\":0}\n"))
	const leafLiteral = "cbaec60099c0209608545ebcd4a48f3a765a943cc1abf1af64fd630c1adfc116"
	if gotDigest := hex.EncodeToString(leafDigest[:]); gotDigest != leafLiteral {
		t.Fatalf("leaf digest = %q, want pinned %q", gotDigest, leafLiteral)
	}
}

func TestShouldMatchEmptySegmentDigestWhenNoLeafDigestsExist_FR007(t *testing.T) {
	const emptyLiteral = "48ddb1adfcf7c3424efadf6550672b399dfa7711fc3ba79d2f5168019a52626e"
	if gotDigest := combineLeafDigests(nil); gotDigest != emptyLiteral {
		t.Fatalf("empty segment digest = %q, want pinned %q", gotDigest, emptyLiteral)
	}
}

func TestShouldMatchNodeDigestWhenPairMatchesPinnedVector_FR007(t *testing.T) {
	leftDigest := [32]byte{0xaa}
	rightDigest := [32]byte{0xbb}
	const nodeLiteral = "7d5f2b2fcbd15aa22c7b17d504db1ef4dac61f171e99ddab2ca4ad0b586c755f"
	gotDigest := hashNodePair(leftDigest, rightDigest)
	if encoded := hex.EncodeToString(gotDigest[:]); encoded != nodeLiteral {
		t.Fatalf("node digest = %q, want pinned %q", encoded, nodeLiteral)
	}
}

func TestShouldDifferWhenNodePairOrderChanges_FR007(t *testing.T) {
	leftDigest := [32]byte{0xaa}
	rightDigest := [32]byte{0xbb}
	forwardDigest := hashNodePair(leftDigest, rightDigest)
	swappedDigest := hashNodePair(rightDigest, leftDigest)
	const forwardLiteral = "7d5f2b2fcbd15aa22c7b17d504db1ef4dac61f171e99ddab2ca4ad0b586c755f"
	const swappedLiteral = "f807be3a18e35efe449cae0a569d90402323fd5a6793954d5943d4c043812747"
	if encoded := hex.EncodeToString(forwardDigest[:]); encoded != forwardLiteral {
		t.Fatalf("forward node digest = %q, want pinned %q", encoded, forwardLiteral)
	}
	if encoded := hex.EncodeToString(swappedDigest[:]); encoded != swappedLiteral {
		t.Fatalf("swapped node digest = %q, want pinned %q", encoded, swappedLiteral)
	}
	if swappedDigest == forwardDigest {
		t.Fatalf("node pair order change kept digest %x", swappedDigest)
	}
}

func TestShouldReturnLeafDigestWhenSegmentHasSingleCell_FR007(t *testing.T) {
	leafDigest := [32]byte{0xaa}
	const leafLiteral = "aa00000000000000000000000000000000000000000000000000000000000000"
	if gotDigest := combineLeafDigests([][32]byte{leafDigest}); gotDigest != leafLiteral {
		t.Fatalf("single leaf segment digest = %q, want pinned %q", gotDigest, leafLiteral)
	}
}
