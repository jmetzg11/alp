why do I need business_management permission, check to see if we can remove that.

need alerts. when there are issues send me an email

make tests and can't 'make deploy' unless they pass

date pickers should be units of time or something easier to use

move to encoding/json/v2

Faster Auth!:  
Supabase now supports asymmetric keys. Your app fetches the public keys once from a JWKS URL, caches them, and verifies offline from then on.

The tradeoff: you can't easily revoke a JWT

Since nothing is looked up, a stolen token stays valid until exp. The usual fix:

- Access token: short-lived (e.g. 15 min to 1 hr), verified without a DB call.
- Refresh token: long-lived, stored in the DB. When the access token expires, the client trades the refresh token for a new one. This step does hit the DB, so you can
  revoke users there.

This is the main difference from the session tokens in Let's Go Further. Those are looked up in the DB on every request, so they can be revoked instantly, but each
lookup costs a round trip.
