// The protected schedule owns the allowlist. Repository editors cannot add approvals here.
const rules = JSON.parse(process.env.SELFHOST_UPDATE_RULES || '[]');
const securityOnly = process.env.SELFHOST_SECURITY_ONLY === 'true';
const packageRules = [];
for (const rule of rules) {
  if (!/^[a-z0-9][a-z0-9./_-]+$/.test(rule.name) || !Number.isInteger(rule.ageDays) || rule.ageDays < 1) {
    throw Error('Invalid service policy');
  }
  const matchPackageNames = [rule.name];
  packageRules.push({ matchPackageNames, minimumReleaseAge: rule.ageDays + ' days' });
  if (rule.exclude === true) {
    packageRules.push({ matchPackageNames, enabled: false });
  } else if (rule.stateless === true && rule.approved === true &&
             !/gitlab|authentik|redis|mongo|maria|sql|valkey|vault|openbao|elastic|seaweed|kafka|rabbitmq|keycloak|clickhouse|ldap/.test(rule.name)) {
    packageRules.push({ matchPackageNames, matchUpdateTypes: ['patch'], automerge: true,
      automergeType: 'pr', ignoreTests: false, platformAutomerge: false });
  }
}
module.exports = {
  vulnerabilityAlerts: { enabled: true, automerge: false, addLabels: ['security', 'selfhost-update'] },
  force: { packageRules: securityOnly ? [...packageRules, {matchPackageNames:['*'], enabled:false}] : packageRules },
  allowedCommands: [], allowScripts: false,
};
