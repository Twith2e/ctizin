package importer

import "testing"

func TestPhotoIsAllOrNothing(t *testing.T) {
	full := map[string]string{
		"photo_url": "https://upload.wikimedia.org/x.jpg", "photo_credit": "A / Wikimedia Commons",
		"photo_license": "cc-by-4.0", "photo_source_url": "https://commons.wikimedia.org/wiki/File:x.jpg",
		"photo_retrieved_on": "2026-12-24",
	}
	rc := &rowCtx{vals: full}
	if got := rc.photo(); rc.err != nil || got[0] != full["photo_url"] || got[4] != "2026-12-24" {
		t.Errorf("complete photo: %v, %v", got, rc.err)
	}

	rc = &rowCtx{vals: map[string]string{}}
	if got := rc.photo(); rc.err != nil || got[0] != nil || got[2] != nil {
		t.Errorf("no photo should be all NULL: %v, %v", got, rc.err)
	}

	for _, drop := range []string{"photo_credit", "photo_license", "photo_source_url", "photo_retrieved_on"} {
		v := map[string]string{}
		for k, s := range full {
			if k != drop {
				v[k] = s
			}
		}
		rc = &rowCtx{vals: v}
		rc.photo()
		if rc.err == nil {
			t.Errorf("a photo without %s should be refused", drop)
		}
	}
}
