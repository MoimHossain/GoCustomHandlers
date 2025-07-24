// Role assignment for Function App to access Data Collection Rule
@description('Data Collection Rule resource ID')
param dataCollectionRuleId string

@description('Principal ID of the Function App managed identity')
param functionAppPrincipalId string

// Role assignment for Function App to send data to DCR
resource monitoringMetricsPublisherRole 'Microsoft.Authorization/roleAssignments@2022-04-01' = {
  name: guid(dataCollectionRuleId, functionAppPrincipalId, 'b946bace-7a5b-4a4b-9e22-a53a8e6c6e4a')
  scope: resourceGroup()
  properties: {
    roleDefinitionId: subscriptionResourceId('Microsoft.Authorization/roleDefinitions', '3913510d-42f4-4e42-8a64-420c390055eb') // Monitoring Metrics Publisher
    principalId: functionAppPrincipalId
    principalType: 'ServicePrincipal'
  }
}

output roleAssignmentId string = monitoringMetricsPublisherRole.id
