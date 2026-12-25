// 自定义 HTML。切换页面时移动同一个元素，其中的脚本只执行一次
export class CustomContent {
  // 其中按顺序执行的脚本全部执行完
  static ready: Promise<void> = Promise.resolve()
  private static element: HTMLElement | undefined

  // 显示在 place 中，返回取消显示的函数
  static show(html: string, place: HTMLElement): () => void {
    let element = CustomContent.element
    if (element) place.append(element)
    else {
      element = CustomContent.element = document.createElement("div")
      // 与公告正文相同的排版，站点自己的样式优先
      element.className = "markdown"
      element.innerHTML = html
      place.append(element)
      CustomContent.ready = CustomContent.execute(element)
    }
    element.hidden = false
    return () => {
      // 仍留在页面中，脚本才能找到自己的元素
      element.hidden = true
      document.body.append(element)
    }
  }

  // innerHTML 中的脚本不会执行，需要逐个重新创建。与网页自带的脚本一样，
  // 没有 async、defer 的外部脚本加载完后才执行后面的脚本
  private static async execute(element: HTMLElement): Promise<void> {
    const nonce = document.getElementById("site-config")?.nonce
    for (const inert of element.querySelectorAll("script")) {
      // 可能已被前面的脚本删除
      if (!inert.isConnected) continue
      const script = document.createElement("script")
      for (const { name, value } of inert.attributes) {
        script.setAttribute(name, value)
      }
      script.text = inert.text
      if (nonce) script.nonce = nonce
      script.async = inert.hasAttribute("async")
      // 其他类型（module、数据）不阻塞，浏览器不执行的还不会触发 load
      const blocking =
        script.src &&
        !script.async &&
        !script.defer &&
        !script.noModule &&
        /^$|(java|ecma)script/i.test(script.type)
      const finished = new Promise((resolve) => {
        script.onload = script.onerror = resolve
      })
      inert.replaceWith(script)
      if (blocking) await finished
    }
  }
}
