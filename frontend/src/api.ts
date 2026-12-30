// Thin re-export layer so components import the backend API and event helpers
// from a single place.

export * from '../wailsjs/go/main/App'
export { EventsOn, EventsOff } from '../wailsjs/runtime/runtime'
