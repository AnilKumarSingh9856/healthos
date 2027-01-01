package transport

import (
	"crypto/rand"
	"io"
	"net/http"
	"strings"
)

// The fragment stays in the browser. Only a deliberate form submission consumes it.
func verificationPage(w http.ResponseWriter, _ *http.Request) {
	nonce := rand.Text()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+nonce+"'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	_, _ = io.WriteString(w, strings.ReplaceAll(page, "NONCE", nonce))
}

const page = `<!doctype html><html lang="en"><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Verify email · HealthOS</title>
<main><h1>Verify your email</h1><p>Local development only. Use a synthetic password of at least 15 characters.</p>
<form method="post"><label>New password <input type="password" autocomplete="new-password" required minlength="15"></label>
<button disabled>Verify email and create account</button></form><p role="status"></p></main>
<script nonce="NONCE">
const token=location.hash.slice(1), form=document.querySelector("form"), button=form.querySelector("button"), statusText=document.querySelector('[role="status"]');
history.replaceState(null,"",location.pathname);
if(token) button.disabled=false;
else statusText.textContent="Open the link from your verification message.";
form.onsubmit=async event=>{
 event.preventDefault();
 if(button.disabled)return;
 button.disabled=true;
 try {
 const response=await fetch("/api/v1/auth/verify-email",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({token,password:form.querySelector("input").value})});
 const result=await response.json();
 statusText.textContent=result.message;
 if(response.ok){form.reset();form.remove()}else button.disabled=false;
 }catch{statusText.textContent="Could not verify. Try again.";button.disabled=false}
};
</script></html>`

func recoveryPage(w http.ResponseWriter, _ *http.Request) {
	nonce := rand.Text()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+nonce+"'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	_, _ = io.WriteString(w, strings.ReplaceAll(recoveryPageHTML, "NONCE", nonce))
}

const recoveryPageHTML = `<!doctype html><html lang="en"><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Reset password · HealthOS</title>
<main><h1>Reset your password</h1><p>Local development only. Choose a new synthetic password of at least 15 characters.</p>
<form><label for="password">New password</label>
<input id="password" type="password" autocomplete="new-password" required minlength="15">
<button id="submit" type="submit" disabled>Reset password</button></form>
<p id="status" role="status" aria-live="polite"></p></main>
<script nonce="NONCE">
const token=location.hash.slice(1),form=document.querySelector("form"),input=document.querySelector("#password"),button=document.querySelector("#submit"),statusText=document.querySelector("#status");
history.replaceState(null,"",location.pathname);
if(token)button.disabled=false;
else statusText.textContent="Open the recovery link from your synthetic mailbox.";
form.addEventListener("submit",async event=>{
 event.preventDefault();
 if(button.disabled)return;
 button.disabled=true;
 statusText.textContent="";
 try{
  const response=await fetch("/api/v1/auth/reset-password",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({token,password:input.value})});
  const result=await response.json();
  statusText.textContent=result.message;
  if(response.ok){form.reset();form.remove()}
  else button.disabled=false;
 }catch{
  statusText.textContent="Could not reset the password. Try again.";
  button.disabled=false;
 }
});
</script></html>`
