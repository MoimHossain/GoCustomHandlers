// Azure Monitor Data Collection Endpoint and Rule
@description('The location for the data collection endpoint and rule')
param location string = resourceGroup().location

@description('Tags to apply to all resources')
param tags object = {}

@description('Name for the data collection endpoint')
param dceEndpointName string

@description('Name for the data collection rule')
param dcrRuleName string

@description('Log Analytics workspace resource ID')
param logAnalyticsWorkspaceId string

// Data Collection Endpoint (DCE)
resource dataCollectionEndpoint 'Microsoft.Insights/dataCollectionEndpoints@2022-06-01' = {
  name: dceEndpointName
  location: location
  tags: tags
  properties: {
    networkAcls: {
      publicNetworkAccess: 'Enabled'
    }
    description: 'Data Collection Endpoint for OpenTelemetry Azure Function'
  }
}

// Reference to existing Log Analytics workspace
resource logAnalyticsWorkspace 'Microsoft.OperationalInsights/workspaces@2022-10-01' existing = {
  name: last(split(logAnalyticsWorkspaceId, '/'))
}

// Custom table for OpenTelemetry data
resource customTable 'Microsoft.OperationalInsights/workspaces/tables@2022-10-01' = {
  parent: logAnalyticsWorkspace
  name: 'OpenTelemetryData_CL'
  properties: {
    totalRetentionInDays: 30
    plan: 'Analytics'
    schema: {
      name: 'OpenTelemetryData_CL'
      columns: [
        {
          name: 'TimeGenerated'
          type: 'datetime'
        }
        {
          name: 'TraceId'
          type: 'string'
        }
        {
          name: 'SpanId'
          type: 'string'
        }
        {
          name: 'OperationName'
          type: 'string'
        }
        {
          name: 'ServiceName'
          type: 'string'
        }
        {
          name: 'ServiceVersion'
          type: 'string'
        }
        {
          name: 'Level'
          type: 'string'
        }
        {
          name: 'Message'
          type: 'string'
        }
        {
          name: 'StatusCode'
          type: 'int'
        }
        {
          name: 'Duration'
          type: 'real'
        }
        {
          name: 'Properties'
          type: 'dynamic'
        }
      ]
    }
  }
}

// Data Collection Rule (DCR) for OpenTelemetry - depends on custom table
resource dataCollectionRule 'Microsoft.Insights/dataCollectionRules@2022-06-01' = {
  name: dcrRuleName
  location: location
  tags: tags
  dependsOn: [customTable]
  properties: {
    dataCollectionEndpointId: dataCollectionEndpoint.id
    streamDeclarations: {
      'Custom-OpenTelemetryStream': {
        columns: [
          {
            name: 'TimeGenerated'
            type: 'datetime'
          }
          {
            name: 'TraceId'
            type: 'string'
          }
          {
            name: 'SpanId'
            type: 'string'
          }
          {
            name: 'OperationName'
            type: 'string'
          }
          {
            name: 'ServiceName'
            type: 'string'
          }
          {
            name: 'ServiceVersion'
            type: 'string'
          }
          {
            name: 'Level'
            type: 'string'
          }
          {
            name: 'Message'
            type: 'string'
          }
          {
            name: 'StatusCode'
            type: 'int'
          }
          {
            name: 'Duration'
            type: 'real'
          }
          {
            name: 'Properties'
            type: 'dynamic'
          }
        ]
      }
    }
    destinations: {
      logAnalytics: [
        {
          workspaceResourceId: logAnalyticsWorkspaceId
          name: 'workspace'
        }
      ]
    }
    dataFlows: [
      {
        streams: [
          'Custom-OpenTelemetryStream'
        ]
        destinations: [
          'workspace'
        ]
        outputStream: 'Custom-OpenTelemetryData_CL'
        transformKql: 'source'
      }
    ]
    description: 'Data Collection Rule for OpenTelemetry data from Azure Function'
  }
}

// Output values for use in the application
output dataCollectionEndpointUrl string = dataCollectionEndpoint.properties.logsIngestion.endpoint
output dataCollectionRuleImmutableId string = dataCollectionRule.properties.immutableId
output dataCollectionEndpointId string = dataCollectionEndpoint.id
output dataCollectionRuleId string = dataCollectionRule.id
output customTableName string = customTable.name
output streamName string = 'Custom-OpenTelemetryStream'
