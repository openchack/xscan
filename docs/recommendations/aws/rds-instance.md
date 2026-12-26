# RDS Instance

How an RDS database instance managed through `provider-aws-rds` (`Instance.rds.aws.upbound.io`) should be set up. The manifests below are checked against provider v2.11.0 (`v1beta3`).

## No public access

**Checked by:** [`aws/rds/Instance/no-public-access`](https://github.com/openchack/xscan/blob/main/rules/aws/rds/Instance/no-public-access.yaml) (critical)

Leave `spec.forProvider.publiclyAccessible` unset or set it to `false`, and put the instance in private subnets with a DB subnet group, so only clients inside the VPC can reach it.

### Why

With `publiclyAccessible: true`, RDS gives the instance a public IP address and a DNS name that resolves to it from anywhere. The database's only barrier is then its security group and its password:

- One overly wide security group rule, such as `0.0.0.0/0` on port 5432 added "just for a test", opens the database to the whole internet.
- Databases on public addresses are found within hours by scanners that try default and leaked credentials, and known engine vulnerabilities.
- A leaked password is enough for anyone, anywhere, without first getting into your network.

Keeping it private means an attacker needs a foothold in the VPC first, and the security group is a second layer rather than the only one.

### What it looks like

```yaml
apiVersion: rds.aws.upbound.io/v1beta3
kind: Instance
metadata:
  name: orders-db
spec:
  forProvider:
    region: eu-central-1
    engine: postgres
    engineVersion: "16.4"
    instanceClass: db.t4g.medium
    allocatedStorage: 50
    username: app
    manageMasterUserPassword: true
    publiclyAccessible: false
    dbSubnetGroupNameRef:
      name: orders-private   # a SubnetGroup with only private subnets
    vpcSecurityGroupIdRefs:
      - name: orders-db      # allows the app's security group, not 0.0.0.0/0
    storageEncrypted: true
```

### Reaching a private database

People usually make a database public to reach it from a laptop or a CI runner. Safer ways to do that:

- **AWS Systems Manager port forwarding** through an instance in the VPC, with no open inbound ports.
- **A VPN or AWS Client VPN** into the VPC.
- **CI runners inside the VPC**, such as self-hosted runners or AWS CodeBuild in the VPC, for migrations.

### How to fix it

Set `publiclyAccessible: false` on the `Instance`. RDS changes it in place, without replacing the instance: with `applyImmediately: true` the change is applied right away, otherwise in the next maintenance window. The instance's endpoint name stays the same, but it resolves to a private address from then on, so clients outside the VPC lose access. Move them to one of the options above first.

If the instance is in public subnets, also move it to a DB subnet group with private subnets only.

## Encryption at rest

**Checked by:** [`aws/rds/Instance/encryption-at-rest-required`](https://github.com/openchack/xscan/blob/main/rules/aws/rds/Instance/encryption-at-rest-required.yaml) (high)

Set `spec.forProvider.storageEncrypted: true`. To control who can use the key, also set `kmsKeyId` (or `kmsKeyIdRef`) to a customer-managed KMS key; without it, RDS uses the AWS-managed `aws/rds` key.

### Why

An unencrypted instance stores its data, its automated backups, its snapshots and its read replicas in plain form. Anyone who gets a copy of a snapshot, for example through a snapshot shared with the wrong account, can read all of it. Encryption at rest costs nothing extra and has no noticeable performance impact.

Set it explicitly: `storageEncrypted` defaults to `false`, so an instance that leaves it out is unencrypted too. xscan flags an explicit `false` today; an omitted field shows up only in the instance's observed state ([#28](https://github.com/openchack/xscan/issues/28)).

### How to fix it

RDS can't encrypt an existing instance in place, and changing `storageEncrypted` on an existing `Instance` doesn't change it. Move the data to a new, encrypted instance instead:

1. Take a snapshot of the instance.
2. Copy the snapshot with encryption turned on (choose your KMS key).
3. Create a new `Instance` from the encrypted copy, with `snapshotIdentifier` set to it and `storageEncrypted: true`.
4. Switch clients to the new instance, then delete the old one.

Writes made after the snapshot aren't in the copy, so plan a short write freeze, or use AWS Database Migration Service to keep the new instance in sync until you switch.
