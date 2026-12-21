package spotify

import (
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
)

type Client struct {
	RefreshTok   string
	AccessToken  string
	ClientID     string
	ClientSecret string
}

func NewClient(refreshToken, clientID, clientSecret string) *Client {
	return &Client{
		RefreshTok:   refreshToken,
		ClientID:     clientID,
		ClientSecret: clientSecret,
	}
}

func (c *Client) get(url string) (*host.HTTPResponse, error) {
	resp, err := host.HTTPSend(host.HTTPRequest{
		Headers: map[string]string{
			"Authorization": "Bearer " + c.AccessToken,
		},
		Method: "GET",
		URL:    url,
	})
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return nil, fmt.Errorf("empty HTTP response")
	}
	return resp, nil
}

// Simplified structs for Spotify API response
type Playlist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URI  string `json:"uri"`
}

type PlaylistsResponse struct {
	Items []Playlist `json:"items"`
	Next  string     `json:"next"`
}

type Track struct {
	ID     string `json:"id"`
	Title  string `json:"name"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
	ISRC   string `json:"isrc"`
}

type PlaylistTracksResponse struct {
	Items []struct {
		Track struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			ExternalIDs struct {
				ISRC string `json:"isrc"`
			} `json:"external_ids"`
			Artists []struct {
				Name string `json:"name"`
			} `json:"artists"`
			Album struct {
				Name string `json:"name"`
			} `json:"album"`
		} `json:"track"`
	} `json:"items"`
	Next string `json:"next"`
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
}

// GetPlaylists fetches the current user's playlists with pagination.
func (c *Client) GetPlaylists() ([]Playlist, error) {
	var allPlaylists []Playlist
	nextURL := "https://api.spotify.com/v1/me/playlists?limit=50"

	for nextURL != "" {
		res, err := c.get(nextURL)
		if err != nil {
			return nil, err
		}
		if res.StatusCode == 429 {
			return nil, fmt.Errorf("spotify rate limit (429) hit, please wait before trying again")
		}
		if res.StatusCode != 200 {
			return nil, fmt.Errorf("failed to get playlists: status %d, body: %s", res.StatusCode, string(res.Body))
		}

		var response PlaylistsResponse
		if err := json.Unmarshal(res.Body, &response); err != nil {
			return nil, err
		}

		allPlaylists = append(allPlaylists, response.Items...)
		nextURL = response.Next
	}

	return allPlaylists, nil
}

// GetPlaylistTracks fetches tracks from a playlist with pagination.
func (c *Client) GetPlaylistTracks(playlistID string) ([]Track, error) {
	var allTracks []Track
	nextURL := fmt.Sprintf("https://api.spotify.com/v1/playlists/%s/tracks?limit=100", playlistID)

	for nextURL != "" {
		res, err := c.get(nextURL)
		if err != nil {
			return nil, err
		}
		if res.StatusCode == 429 {
			return nil, fmt.Errorf("spotify rate limit (429) hit, please wait before trying again")
		}
		if res.StatusCode != 200 {
			return nil, fmt.Errorf("failed to get tracks for playlist %s: status %d, body: %s", playlistID, res.StatusCode, string(res.Body))
		}

		var response PlaylistTracksResponse
		if err := json.Unmarshal(res.Body, &response); err != nil {
			return nil, err
		}

		for _, item := range response.Items {
			track := Track{
				ID:    item.Track.ID,
				Title: item.Track.Name,
				ISRC:  item.Track.ExternalIDs.ISRC,
			}
			if len(item.Track.Artists) > 0 {
				track.Artist = item.Track.Artists[0].Name
			}
			track.Album = item.Track.Album.Name
			allTracks = append(allTracks, track)
		}
		nextURL = response.Next
	}

	return allTracks, nil
}

// RefreshToken exchanges the refresh token for a new access token.
// Stores the access token internally. Returns a new refresh token if
// Spotify provides one (for token rotation), or empty string otherwise.
func (c *Client) RefreshToken() (string, error) {
	if c.ClientID == "" || c.ClientSecret == "" {
		return "", fmt.Errorf("spotify_client_id or spotify_client_secret not configured")
	}

	tokenURL := "https://accounts.spotify.com/api/token"
	auth := base64.StdEncoding.EncodeToString([]byte(c.ClientID + ":" + c.ClientSecret))
	body := fmt.Sprintf("grant_type=refresh_token&refresh_token=%s", c.RefreshTok)

	res, err := host.HTTPSend(host.HTTPRequest{
		Body: []byte(body),
		Headers: map[string]string{
			"Authorization": "Basic " + auth,
			"Content-Type":  "application/x-www-form-urlencoded",
		},
		Method: "POST",
		URL:    tokenURL,
	})
	if err != nil {
		return "", err
	}
	if res == nil {
		return "", fmt.Errorf("empty HTTP response")
	}
	if res.StatusCode == 429 {
		return "", fmt.Errorf("spotify rate limit (429) on token refresh, please wait")
	}
	if res.StatusCode != 200 {
		return "", fmt.Errorf("failed to refresh token: status %d, body: %s", res.StatusCode, string(res.Body))
	}

	var response TokenResponse
	if err := json.Unmarshal(res.Body, &response); err != nil {
		return "", err
	}

	c.AccessToken = response.AccessToken

	return response.RefreshToken, nil
}
