package gardener

// Keys of the Gardener credentials Secret data, per provider.
const (
	// CredentialKeyAccessKeyID is the access key id of AWS and AliCloud credentials.
	CredentialKeyAccessKeyID = "accessKeyID"
	// CredentialKeyAwsSecretAccessKey is the secret of AWS credentials.
	CredentialKeyAwsSecretAccessKey = "secretAccessKey"
	// CredentialKeyAlicloudAccessKeySecret is the secret of AliCloud credentials.
	CredentialKeyAlicloudAccessKeySecret = "accessKeySecret"

	// CredentialKeyGcpServiceAccountJson is the service account json of GCP credentials.
	CredentialKeyGcpServiceAccountJson = "serviceaccount.json"
	// CredentialKeyGcpProjectID is the project id field inside the GCP service account json.
	CredentialKeyGcpProjectID = "project_id"

	// CredentialKeyAzureSubscriptionID is the subscription id of Azure credentials.
	CredentialKeyAzureSubscriptionID = "subscriptionID"
	// CredentialKeyAzureTenantID is the tenant id of Azure credentials.
	CredentialKeyAzureTenantID = "tenantID"

	// CredentialKeyOpenStackDomainName is the domain name of OpenStack credentials.
	CredentialKeyOpenStackDomainName = "domainName"
	// CredentialKeyOpenStackTenantName is the tenant name of OpenStack credentials.
	CredentialKeyOpenStackTenantName = "tenantName"
)
