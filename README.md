# alp

A private Instagram analytics dashboard for Alp. Alp makes collaboration posts with partners, and alp tracks how those posts perform (views and engagement: likes, comments, shares, saves), grouped by partner and by partner category (UFC, golf, ...).

## How it works

There are two separate logins:

| | Who | What it's for |
|---|---|---|
| **alp sign-in** | Me and Alp's staff | Gets them into the dashboard. HTTP Basic Auth with two shared logins (admin and Alp) from `ADMIN_NAME`/`ADMIN_PASS` and `ALP_NAME`/`ALP_PASS`. |
| **Connect Instagram** | Alp's Instagram account, once | Gives alp permission to read the account's data. alp stores the token in `accounts`. |

The Instagram token is how alp reads data from Meta. It never decides who can see the dashboard. Every route on the `protected` mux requires a login. Only `/ping` and `/static/` are public.

### Connect Instagram

Uses Instagram API with **Facebook Login**, because only that gets `collaborative_media` (collabs a partner creates and invites Alp to) and the `collaborators` field. The Instagram account must be Business or Creator and linked to a Facebook Page. Alp's is.

1. alp redirects to Facebook's OAuth dialog with the app ID, the redirect URI, the scopes (`instagram_basic`, `instagram_manage_insights`, `pages_show_list`, `pages_read_engagement`) and a random `state`.
2. Facebook redirects back to `/auth/facebook/callback?code=...&state=...`.
3. alp checks `state`, exchanges the `code` for a user token, then for a long-lived one (about 60 days).
4. alp finds the Page and its linked Instagram account (`/me/accounts`, then `instagram_business_account`), and saves the Instagram ID and token in `accounts`.

The Meta app stays in development mode, so only Facebook users with a role on the app can log in. Whoever connects Alp's account must log in with a Facebook account that manages Alp's Page and be added as a tester on the app.

A collab only shows up if it was posted on Instagram. Partners whose Instagram and Facebook aren't connected sometimes post Facebook-only.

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

- [x] **Test account:** link the dummy Instagram to a test Facebook Page (steps in `notes.txt`)
- [ ] **Meta app setup:** add the Facebook Login for Business product, set the redirect URI, put `META_APP_ID`/`META_APP_SECRET` in `.env`
- [ ] **Check collab metrics:** in the Graph API Explorer, confirm `/{ig-user-id}/collaborative_media` returns views and likes for a collab the dummy account was invited to
- [ ] **Connect Instagram:** the redirect, the callback, the token exchanges, saving the token to `accounts`
- [ ] **Token refresh** before the 60-day expiry
- [ ] **Posts page:** Alp's recent media with views and engagement
- [ ] **Partnerships:** partners, categories, linking posts to partners, HTMX edit pages
- [ ] **Partnership analytics:** totals per partner and per category
- [ ] Add the Instagram CDN to the CSP `img-src`
- [ ] Deploy to Fly.io
