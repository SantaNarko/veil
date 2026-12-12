const { contextBridge, ipcRenderer } = require('electron');

contextBridge.exposeInMainWorld('veil', {
  checkUpdates: () => ipcRenderer.invoke('updater:check'),
  listServers: () => ipcRenderer.invoke('servers:list'),
  addServer: (name, config) => ipcRenderer.invoke('servers:add', { name, config }),
  renameServer: (id, name) => ipcRenderer.invoke('servers:rename', { id, name }),
  removeServer: (id) => ipcRenderer.invoke('servers:remove', id),
  openFile: () => ipcRenderer.invoke('servers:openFile'),
  getSettings: () => ipcRenderer.invoke('settings:get'),
  setSettings: (patch) => ipcRenderer.invoke('settings:set', patch),
  status: () => ipcRenderer.invoke('vpn:status'),
  connect: (id) => ipcRenderer.invoke('vpn:connect', id),
  disconnect: () => ipcRenderer.invoke('vpn:disconnect'),
  addUsage: (rx, tx) => ipcRenderer.invoke('usage:add', { rx, tx }),
});
