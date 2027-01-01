import { azureResourceForm } from './azureResourceForm';

export const keyVaultForm = azureResourceForm({
  kind: 'KeyVaultRequest',
  title: 'Azure Key Vault',
  description: 'A Key Vault in a new or an existing resource group',
  resourceGroupChoice: true,
  nameSuffix: 'kv',
  nameKind: 'keyvault',
  namingHelp: 'The vault name is kv, the application name, the environment and a short hash.',
});

export const storageAccountForm = azureResourceForm({
  kind: 'StorageAccountRequest',
  title: 'Azure Storage Account',
  description:
    'A storage account in a new or an existing resource group, provisioned by Crossplane',
  resourceGroupChoice: true,
  nameSuffix: 'sa',
  nameKind: 'storage',
  namingHelp: 'The account name is tek, the application name, the environment, a short hash and sa.',
});

export const storageAccountTerraformForm = azureResourceForm({
  kind: 'StorageAccountTerraformRequest',
  title: 'Azure Storage Account (Terraform)',
  description: 'A storage account in your team resource group, provisioned by Terraform',
  nameSuffix: 'sa-tf',
  namingHelp: 'The account name is derived from the application name and environment.',
});
