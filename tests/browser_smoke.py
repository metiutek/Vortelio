"""Run with Python and Playwright Chromium. No external traffic or payment."""
from pathlib import Path
from urllib.parse import urlsplit

from playwright.sync_api import sync_playwright


ROOT = Path(__file__).resolve().parents[1]
WEB = ROOT / "website/frontend"
ORIGIN = "http://localhost"
MOCK_AUTH = """
window.firebase = {apps: [1], auth: () => ({
  onAuthStateChanged(callback) {
    callback(sessionStorage.getItem('signed')
      ? {email: 'user@example.org', getIdToken: async () => 'mock'} : null);
  },
  signInWithEmailAndPassword() {
    sessionStorage.setItem('signed', '1');
    location.reload();
  }
})};
"""


def run(browser, name, checkout=False):
    page = browser.new_page(viewport={"width": 320, "height": 480})
    page.set_default_timeout(6000)
    errors, orders = [], []
    lan_requests = []
    page.on("pageerror", lambda error: errors.append(str(error)))

    def route(request_route):
        req = request_route.request
        url = urlsplit(req.url)
        if url.hostname == "home.test":
            lan_requests.append(url.path)
            if req.method == "OPTIONS":
                request_route.fulfill(status=204, headers={
                    "Access-Control-Allow-Origin": ORIGIN,
                    "Access-Control-Allow-Headers": "authorization,content-type",
                    "Access-Control-Allow-Methods": "GET,POST",
                })
                return
            headers = {"Access-Control-Allow-Origin": ORIGIN}
            if req.headers.get("authorization") != "Bearer test-key":
                request_route.fulfill(status=401, headers=headers)
            elif url.path == "/api/models":
                request_route.fulfill(headers=headers, json={"models": [
                    {"type": "llm", "name": "sample", "tag": "4b"}]})
            elif url.path == "/api/generate":
                payload = req.post_data_json
                orders.append(payload)
                request_route.fulfill(headers=headers, content_type="application/x-ndjson",
                                      body='{"response":"LAN reply","done":false}\n{"done":true}\n')
            else:
                request_route.abort()
        elif checkout and url.hostname == "www.gstatic.com":
            request_route.fulfill(content_type="application/javascript", body=MOCK_AUTH)
        elif url.hostname != "localhost":
            request_route.abort()
        elif url.path == "/api/checkout":
            orders.append((req.headers.get("authorization"), req.post_data_json["plan"]))
            request_route.fulfill(json={"url": ORIGIN + "/success.html"})
        elif url.path.startswith("/api/"):
            request_route.fulfill(json={})
        elif url.path == "/ui.html":
            request_route.fulfill(path=ROOT / "vortelio/internal/server/ui.html")
        else:
            path = (WEB / url.path.lstrip("/")).resolve()
            if WEB in path.parents and path.is_file():
                request_route.fulfill(path=path)
            else:
                request_route.abort()

    page.route("**/*", route)
    page.goto(f"{ORIGIN}/{name}.html")
    if checkout:
        page.locator('[data-plan="pro"] button').click()
        page.locator("#email").fill("user@example.org")
        page.locator("#password").fill("mock")
        page.locator("#submit-btn").click()
        page.wait_for_url("**/success.html")
        assert orders == [("Bearer mock", "pro")], orders
    elif name == "ui":
        page.locator("#auth-skip button").click()
        page.locator("#onboarding-overlay a[onclick*=onbSkip]").click()
    elif name == "index":
        page.locator(".install-tab").last.click()
        page.locator("#cmd-win button").click()
    elif name == "login":
        page.locator("#tab-up").click()
        assert page.locator("#submit-btn").is_disabled()
    for width in (320, 390, 768, 1280):
        page.set_viewport_size({"width": width, "height": 760})
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth"), (name, width)
    if name == "ui":
        page.set_viewport_size({"width": 390, "height": 700})
        page.locator("#model-btn").click()
        box = page.locator("#model-dd").bounding_box()
        assert box and 0 <= box["x"] <= 390 - box["width"], box
        page.set_viewport_size({"width": 1280, "height": 760})
        page.locator('.nav-item[onclick="openSettings()"]').click()
        page.locator("#remote-url-input").fill("http://home.test:11500")
        page.locator("#remote-key-input").fill("wrong")
        connect = page.locator('button[onclick="saveRemoteSettings()"]')
        connect.click()
        page.locator("#remote-status").filter(has_text="rejected").wait_for()
        assert not page.locator("#remote-topbar-badge").is_visible()
        page.locator("#remote-key-input").fill("test-key")
        page.locator("#remote-cpu").check()
        connect.click()
        page.locator("#remote-status").filter(has_text="Connected").wait_for()
        page.locator(".settings-close").click()
        page.locator("#model-btn").click()
        page.locator('.mp-row[data-v^="lan:"]').click()
        page.locator("#inp").fill("Hello")
        page.locator("#inp").press("Enter")
        page.locator("#msgs").filter(has_text="LAN reply").wait_for()
        assert len(orders) == 1 and orders[0]["model"] == "llm/sample:4b"
        assert orders[0]["force_cpu"] is True
        assert "agentic" not in orders[0] and "tools_enabled" not in orders[0]
        page.locator("#remote-topbar-badge").click()
        page.locator('button[onclick="clearRemoteSettings()"]').click()
        assert not page.locator("#remote-topbar-badge").is_visible()
        assert set(lan_requests) == {"/api/models", "/api/generate"}
    assert not errors, (name, errors)
    page.close()


if __name__ == "__main__":
    with sync_playwright() as pw:
        chromium = pw.chromium.launch()
        for screen in ("index", "login", "success", "privacy", "terms", "ui"):
            run(chromium, screen)
        run(chromium, "index", checkout=True)
        chromium.close()
        print("Browser smoke tests passed.")
