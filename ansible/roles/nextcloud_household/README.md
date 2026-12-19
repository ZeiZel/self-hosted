# Nextcloud household provisioning

Run `nextcloud_household.yml` only as an explicit, separate operator action.
Set `nextcloud_household_enabled: true`, `nextcloud_provisioning_url` to a
certificate-verified HTTPS origin reachable through a private administrator
network, `nextcloud_provisioning_user` and `nextcloud_provisioning_password` to
an administrator and its app password from Ansible Vault, and
`nextcloud_household_groups` to a mapping of `household-` group names to
existing approved user IDs. Invoke the playbook with `--tags nextcloud_household`.
No external API route is created by this workflow. The private HTTPS endpoint
and its network restrictions must already exist and must not bypass public
browser authentication.

The role creates missing local groups and adds missing members through the
[Nextcloud OCS provisioning API](https://docs.nextcloud.com/server/stable/admin_manual/configuration_user/user_provisioning_api.html).
It fails if an existing managed group has unexpected members; remove those
members and revoke their sessions and app passwords before rerunning. The role
does not delete users or remove groups. Store its app password in Ansible Vault,
rotate it after use, and restrict its network access.

Nextcloud normally provides each account its own home directory. Group membership
alone does not stop users from creating shares, expose or restrict DAV, revoke
previous shares, or establish tenant isolation. Review and restrict sharing and
existing shares independently before relying on personal-data isolation. DAV
and native app-password clients have no supported public path in maximum mode;
the browser gateway cannot authenticate them as native clients. GitLab API,
registry, Git SSH, runner and webhook clients are also unavailable through the
browser gateway. A future machine route requires a private mutually authenticated
ingress, upstream protocol credentials, scoped authorization, revocation and
independent enforcement evidence; no such route is installed by this role.
