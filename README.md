# alp

A private Instagram analytics dashboard for Alp. Alp makes collaboration posts with partners, and alp tracks how those posts perform (views and engagement: likes, comments, shares, saves), grouped by partner and by partner category (UFC, golf, ...).

## How it works

There are two separate logins:

| | Who | What it's for |
|---|---|---|
| **alp sign-in** | Alp's staff | Gets them into the dashboard. Email and password with a session cookie. Nobody can sign up; an admin creates the accounts. |
| **Connect Instagram** | Alp's Instagram account, once | Gives alp permission to read the account's data. alp stores the token in `accounts`. |

The Instagram token is how alp reads data from Meta. It never decides who can see the dashboard. Every page except `/login` requires an alp session.

### Connect Instagram

Collab metrics may require Instagram API with **Facebook Login**. Test this with the Graph API Explorer before building the login (see the to-do list). The steps below are for Instagram Login. The Facebook Login version works the same way but goes through a Facebook Page.

1. alp redirects to `instagram.com/oauth/authorize` with the app ID, the redirect URI, the scopes (`instagram_business_basic`, `instagram_business_manage_insights`) and a random `state`.
2. Instagram redirects back to `/auth/instagram/callback?code=...&state=...`.
3. alp checks `state`, exchanges the `code` for a short-lived token (valid 1 hour), then exchanges that for a long-lived token (valid about 60 days).
4. alp saves the token and its expiry in `accounts`, and refreshes the token before it expires.

The Meta app stays in development mode. An Instagram account can connect once it has been invited as an Instagram tester in the Meta developer dashboard and has accepted the invite.

### Partnerships

Partners are edited inside alp (HTMX pages):

- **Partner:** name, Instagram username, category
- **Category:** UFC, golf, ...
- **Collab post:** an Instagram media ID linked to one or more partners. Its views and engagement come from the Graph API.

## Development

```sh
cp .env.example .env    # then fill in the values
make run                # applies migrations, then serves http://localhost:4000
make check              # templ generate, fmt, vet, test; run before committing
make migration name=create_users
```

Dev and production share **one Supabase database** so that development uses real Instagram data. `make migrate-down` changes real data.

Secrets go only in `.env` locally (it's gitignored) and in `fly secrets` in production. Keep `.env.example` blank.

## To do

- [ ] **Choose the login type:** in the Graph API Explorer, using the dummy account, check whether collab posts created by a partner return views and likes (`/me/collaborative_media`). If they do, use Facebook Login.
- [ ] **alp sign-in:** `users` table (bcrypt passwords), sessions stored in Postgres, `requireAuth` middleware, CSRF protection, login/logout pages, a command to create a user
- [ ] **Meta app setup:** add the Instagram Login product, set the redirect URI, put `META_APP_ID`/`META_APP_SECRET` in `.env`
- [ ] **Connect Instagram:** the redirect, the callback, the token exchanges, saving the token to `accounts`
- [ ] **Token refresh** before the 60-day expiry
- [ ] **Posts page:** Alp's recent media with views and engagement
- [ ] **Partnerships:** partners, categories, linking posts to partners, HTMX edit pages
- [ ] **Partnership analytics:** totals per partner and per category
- [ ] Add the Instagram CDN to the CSP `img-src`
- [ ] Encrypt access tokens at rest
- [ ] Deploy to Fly.io
