import { syncModules } from './module-discovery.mjs'
const changed = syncModules()
console.log(changed.length ? `Updated ${changed.join(', ')}` : 'Module configuration is current')
