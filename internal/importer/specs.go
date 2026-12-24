package importer

// specs lists the sheets in the order they must load: a sheet can only refer to
// rows from sheets above it.
func specs() []spec {
	return []spec{
		{
			file: "sources.csv", table: "sources", updatedAt: true,
			needs: []string{"title", "publisher", "kind", "retrieved_on"},
			columns: []column{
				{"title", ""}, {"publisher", ""}, {"kind", ""}, {"url", ""},
				{"file_path", ""}, {"published_on", "date"}, {"retrieved_on", "date"}, {"notes", ""},
			},
			build: func(rc *rowCtx) []any {
				return []any{
					rc.req("title"), rc.req("publisher"), rc.req("kind"), rc.opt("url"),
					rc.opt("file"), rc.fullDate("published_on", false), rc.fullDate("retrieved_on", true), rc.opt("notes"),
				}
			},
		},
		{
			file: "geo_units.csv", table: "geo_units", updatedAt: true, cite: "geo_unit_id",
			needs: []string{"name", "kind", "valid_from"},
			columns: []column{
				{"name", ""}, {"kind", ""}, {"capital", ""}, {"valid_from", "date"},
				{"valid_from_precision", "date_precision"}, {"valid_to", "date"},
			},
			build: func(rc *rowCtx) []any {
				return []any{
					rc.req("name"), rc.req("kind"), rc.opt("capital"), rc.fullDate("valid_from", true),
					rc.withDefault("valid_from_precision", precDay), rc.fullDate("valid_to", false),
				}
			},
		},
		{
			file: "geo_links.csv", table: "geo_links", cite: "geo_link_id",
			needs: []string{"from", "to", "kind", "valid_from"},
			columns: []column{
				{"from_id", ""}, {"to_id", ""}, {"kind", ""}, {"valid_from", "date"}, {"valid_to", "date"},
			},
			build: func(rc *rowCtx) []any {
				return []any{
					rc.ref("from", "geo_units", true), rc.ref("to", "geo_units", true), rc.req("kind"),
					rc.fullDate("valid_from", true), rc.fullDate("valid_to", false),
				}
			},
		},
		{
			file: "parties.csv", table: "parties", updatedAt: true, cite: "party_id",
			needs: []string{"name", "acronym", "founded", "dissolved"},
			columns: []column{
				{"name", ""}, {"acronym", ""}, {"founded_date", "date"}, {"founded_precision", "date_precision"},
				{"dissolved_date", "date"}, {"dissolved_precision", "date_precision"},
			},
			build: func(rc *rowCtx) []any {
				fd, fp := rc.knownDate("founded")
				dd, dp := rc.endDate("dissolved")
				return []any{rc.req("name"), rc.req("acronym"), fd, fp, dd, dp}
			},
		},
		{
			file: "party_names.csv", table: "party_names", cite: "party_name_id",
			needs: []string{"party", "name"},
			columns: []column{
				{"party_id", ""}, {"name", ""}, {"acronym", ""}, {"start_year", ""}, {"end_year", ""},
			},
			build: func(rc *rowCtx) []any {
				return []any{
					rc.ref("party", "parties", true), rc.req("name"), rc.opt("acronym"),
					rc.optInt("start_year"), rc.optInt("end_year"),
				}
			},
		},
		{
			file: "party_links.csv", table: "party_links", cite: "party_link_id",
			needs: []string{"from_party", "to_party", "kind", "happened"},
			columns: []column{
				{"from_party_id", ""}, {"to_party_id", ""}, {"kind", ""},
				{"happened_date", "date"}, {"happened_precision", "date_precision"},
			},
			build: func(rc *rowCtx) []any {
				d, p := rc.knownDate("happened")
				return []any{
					rc.ref("from_party", "parties", true), rc.ref("to_party", "parties", true), rc.req("kind"), d, p,
				}
			},
		},
		{
			file: "people.csv", table: "people", updatedAt: true, cite: "person_id",
			needs: []string{"full_name", "sort_name", "gender", "birth_date",
				"photo_url", "photo_credit", "photo_license", "photo_source_url", "photo_retrieved_on"},
			columns: []column{
				{"full_name", ""}, {"sort_name", ""}, {"gender", ""},
				{"birth_date", "date"}, {"birth_date_precision", "date_precision"},
				{"photo_path", ""}, {"photo_credit", ""}, {"photo_license", ""},
				{"photo_source_url", ""}, {"photo_retrieved_on", "date"},
			},
			build: func(rc *rowCtx) []any {
				d, p := rc.knownDate("birth_date")
				row := []any{rc.req("full_name"), rc.req("sort_name"), rc.opt("gender"), d, p}
				return append(row, rc.photo()...)
			},
		},
		{
			file: "person_names.csv", table: "person_names", updatedAt: true, cite: "person_name_id",
			needs: []string{"person", "name", "kind"},
			columns: []column{
				{"person_id", ""}, {"name", ""}, {"kind", ""}, {"normalized_name", ""},
			},
			build: func(rc *rowCtx) []any {
				return []any{
					rc.ref("person", "people", true), rc.req("name"), rc.req("kind"), normalizeName(rc.get("name")),
				}
			},
		},
		{
			file: "office_types.csv", table: "office_types", updatedAt: true,
			needs:   []string{"name", "level"},
			columns: []column{{"name", ""}, {"level", ""}},
			build: func(rc *rowCtx) []any {
				return []any{rc.req("name"), rc.req("level")}
			},
		},
		{
			file: "offices.csv", table: "offices", updatedAt: true,
			needs:   []string{"office_type", "geo_unit", "name"},
			columns: []column{{"office_type_id", ""}, {"geo_unit_id", ""}, {"name", ""}},
			build: func(rc *rowCtx) []any {
				return []any{
					rc.ref("office_type", "office_types", true), rc.ref("geo_unit", "geo_units", true), rc.req("name"),
				}
			},
		},
		{
			file: "elections.csv", table: "elections", updatedAt: true, cite: "election_id", gated: true,
			needs: []string{"office", "held_on", "cycle", "kind", "status"},
			columns: []column{
				{"office_id", ""}, {"held_on", "date"}, {"cycle", ""}, {"kind", ""}, {"status", ""},
				{"registered", ""}, {"accredited", ""}, {"valid_votes", ""}, {"rejected_votes", ""}, {"notes", ""},
			},
			build: func(rc *rowCtx) []any {
				return []any{
					rc.ref("office", "offices", true), rc.fullDate("held_on", true), rc.reqInt("cycle"),
					rc.req("kind"), rc.req("status"),
					rc.optInt("registered"), rc.optInt("accredited"), rc.optInt("valid_votes"),
					rc.optInt("rejected_votes"), rc.opt("notes"),
				}
			},
		},
		{
			file: "candidacies.csv", table: "candidacies", updatedAt: true, cite: "candidacy_id", gated: true,
			needs: []string{"election", "person"},
			columns: []column{
				{"election_id", ""}, {"person_id", ""}, {"party_id", ""}, {"running_mate_id", ""},
				{"ballot_status", ""}, {"votes", ""}, {"outcome", ""}, {"notes", ""},
			},
			build: func(rc *rowCtx) []any {
				return []any{
					rc.ref("election", "elections", true), rc.ref("person", "people", true),
					rc.ref("party", "parties", false), rc.ref("running_mate", "people", false),
					rc.withDefault("ballot_status", "on_ballot"), rc.optInt("votes"),
					rc.withDefault("outcome", "pending"), rc.opt("notes"),
				}
			},
		},
		{
			file: "court_rulings.csv", table: "court_rulings", updatedAt: true, cite: "court_ruling_id",
			needs: []string{"election", "court", "decided_on", "summary"},
			columns: []column{
				{"election_id", ""}, {"court", ""}, {"decided_on", "date"}, {"summary", ""},
			},
			build: func(rc *rowCtx) []any {
				return []any{
					rc.ref("election", "elections", true), rc.req("court"),
					rc.fullDate("decided_on", true), rc.req("summary"),
				}
			},
		},
		{
			file: "party_memberships.csv", table: "party_memberships", updatedAt: true, cite: "party_membership_id", gated: true,
			needs: []string{"person", "party", "start", "end"},
			columns: []column{
				{"person_id", ""}, {"party_id", ""}, {"start_date", "date"}, {"start_precision", "date_precision"},
				{"end_date", "date"}, {"end_precision", "date_precision"}, {"notes", ""},
			},
			build: func(rc *rowCtx) []any {
				sd, sp := rc.knownDate("start")
				ed, ep := rc.endDate("end")
				return []any{
					rc.ref("person", "people", true), rc.ref("party", "parties", false), sd, sp, ed, ep, rc.opt("notes"),
				}
			},
		},
		{
			file: "terms.csv", table: "terms", updatedAt: true, cite: "term_id", gated: true,
			needs: []string{"person", "office", "title", "start", "end", "how_selected"},
			columns: []column{
				{"person_id", ""}, {"office_id", ""}, {"party_id", ""}, {"title", ""}, {"capacity", ""},
				{"start_date", "date"}, {"start_precision", "date_precision"},
				{"end_date", "date"}, {"end_precision", "date_precision"},
				{"how_selected", ""}, {"how_ended", ""}, {"candidacy_id", ""}, {"notes", ""},
			},
			build: func(rc *rowCtx) []any {
				sd, sp := rc.knownDate("start")
				ed, ep := rc.endDate("end")
				return []any{
					rc.ref("person", "people", true), rc.ref("office", "offices", true), rc.ref("party", "parties", false),
					rc.req("title"), rc.withDefault("capacity", "substantive"), sd, sp, ed, ep,
					rc.req("how_selected"), rc.opt("how_ended"), rc.ref("candidacy", "candidacies", false), rc.opt("notes"),
				}
			},
		},
	}
}
