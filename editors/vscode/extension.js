// VS Code client for the Aethium language server.
//
// The server is the `aethium lsp` subcommand, which speaks JSON-RPC over stdio.
const path = require('path');
const { workspace } = require('vscode');
const { LanguageClient, TransportKind } = require('vscode-languageclient/node');

let client;

function activate(context) {
  const configured = workspace.getConfiguration('aethium').get('serverPath') || 'aethium';

  const serverOptions = {
    run: { command: configured, args: ['lsp'], transport: TransportKind.stdio },
    debug: { command: configured, args: ['lsp'], transport: TransportKind.stdio },
  };

  const clientOptions = {
    documentSelector: [{ scheme: 'file', language: 'aethium' }],
    synchronize: {
      fileEvents: workspace.createFileSystemWatcher('**/*.aeth'),
    },
  };

  client = new LanguageClient(
    'aethium-lang',
    'Aethium Language Server',
    serverOptions,
    clientOptions
  );

  context.subscriptions.push(client.start());
}

function deactivate() {
  if (!client) {
    return undefined;
  }
  return client.stop();
}

module.exports = { activate, deactivate };
