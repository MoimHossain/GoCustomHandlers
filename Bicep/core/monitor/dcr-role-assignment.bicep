// Role assignment for Function App to access Data Collection Rule
@description('Data Collection Rule resource ID')
param dataCollectionRuleId string

@description('Principal ID of the Function App managed identity')
param functionAppPrincipalId string

// Reference to the existing Data Collection Rule
resource dataCollectionRule 'Microsoft.Insights/dataCollectionRules@2022-06-01' existing = {
  name: last(split(dataCollectionRuleId, '/'))
}

// Role assignment for Function App to send data to DCR
resource monitoringMetricsPublisherRole 'Microsoft.Authorization/roleAssignments@2022-04-01' = {
  name: guid(dataCollectionRuleId, functionAppPrincipalId, '3913510d-42f4-4e42-8a64-420c390055eb')
  scope: dataCollectionRule
  properties: {
    roleDefinitionId: subscriptionResourceId('Microsoft.Authorization/roleDefinitions', '3913510d-42f4-4e42-8a64-420c390055eb') // Monitoring Metrics Publisher
    principalId: functionAppPrincipalId
    principalType: 'ServicePrincipal'
  }
}

output roleAssignmentId string = monitoringMetricsPublisherRole.id
