self.addEventListener('install', () => self.skipWaiting())
self.addEventListener('activate', (event) =>
  event.waitUntil(self.clients.claim())
)

self.addEventListener('push', (event) => {
  let notification = {}
  try {
    notification = event.data ? event.data.json() : {}
  } catch {
    notification = { title: event.data ? event.data.text() : 'NodeByte' }
  }

  event.waitUntil(
    (async () => {
      const windows = await self.clients.matchAll({
        type: 'window',
        includeUncontrolled: true,
      })
      const visible = windows.some(
        (client) => client.visibilityState === 'visible'
      )
      const inApp = notification.show_in_app !== false
      const asPush = notification.show_as_push !== false

      if (inApp && visible) {
        windows.forEach((client) =>
          client.postMessage({ type: 'SHOW_NOTIFICATION', notification })
        )
        return
      }

      if (asPush) {
        await self.registration.showNotification(
          notification.title || 'NodeByte',
          {
            body: notification.body || '',
            icon: notification.icon || '/logo.png',
            badge: notification.badge || notification.icon || '/logo.png',
            data: { url: notification.url || '/notifications' },
            tag: notification.tag,
          }
        )
      }
    })()
  )
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const target = new URL(
    event.notification.data?.url || '/notifications',
    self.location.origin
  )

  event.waitUntil(
    (async () => {
      const windows = await self.clients.matchAll({
        type: 'window',
        includeUncontrolled: true,
      })
      const sameOrigin = windows.find(
        (client) => new URL(client.url).origin === self.location.origin
      )
      if (sameOrigin && target.origin === self.location.origin) {
        await sameOrigin.focus()
        return sameOrigin.navigate(target.href)
      }
      return self.clients.openWindow(target.href)
    })()
  )
})
