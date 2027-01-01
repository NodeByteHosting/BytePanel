declare module '@novnc/novnc' {
  interface RFBOptions {
    credentials?: { username?: string; password?: string; target?: string }
    wsProtocols?: string[]
    shared?: boolean
  }

  export default class RFB extends EventTarget {
    constructor(target: HTMLElement, url: string, options?: RFBOptions)
    scaleViewport: boolean
    resizeSession: boolean
    viewOnly: boolean
    background: string
    disconnect(): void
    sendCredentials(credentials: { password?: string }): void
    sendCtrlAltDel(): void
    focus(): void
  }
}
