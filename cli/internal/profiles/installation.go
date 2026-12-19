package profiles

// Existing installations retain their registry choices until a reviewed migration.
func RetainedPackage(id string) bool {
	switch id {
	case "vault", "consul", "valkey", "minio", "bytebase", "teamcity", "youtrack", "hub":
		return true
	}
	return false
}

func InstallationCatalog(all []Info, fresh bool) []Info {
	if !fresh {
		return all
	}
	result := make([]Info, 0, len(all))
	for _, pkg := range all {
		if RetainedPackage(pkg.ID) {
			continue
		}
		deps := []string{}
		for _, dep := range pkg.Dependencies {
			switch dep {
			case "vault", "consul", "valkey", "minio":
				continue
			}
			deps = append(deps, dep)
		}
		pkg.Dependencies = deps
		result = append(result, pkg)
	}
	return result
}

func InstallationProfile(p Profile, fresh bool) Profile {
	if !fresh {
		return p
	}
	ids := []string{}
	for _, id := range p.Packages {
		if RetainedPackage(id) {
			continue
		}
		// Databases enter the selection via consumers or an explicit operator choice.
		switch id {
		case "postgres", "mysql", "mongodb", "rabbitmq", "clickhouse":
			continue
		}
		ids = append(ids, id)
	}
	switch p.Name {
	case "developer", "team", "business", "enterprise":
		ids = append(ids, "gitlab-ingress", "plane", "n8n")
	}
	switch p.Name {
	case "team", "business", "enterprise":
		ids = append(ids, "affine", "stalwart", "stoat")
	}
	if p.Name == "enterprise" {
		ids = append(ids, "backstage", "dependency-track", "defectdojo", "sonarqube", "flipt-dev", "flipt-staging", "flipt-prod")
	}
	p.Packages = ids
	return p
}
