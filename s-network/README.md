# S-Network: Social Networking Platform

# S-Network Chat Application

This application includes a private messaging feature that allows users to chat with other users.

## Features

- **Standard Chat**: Basic private messaging functionality
- **Improved Chat**: Enhanced chat experience with typing indicators and read receipts

## Setup and Running the Application

### Running the Backend (Windows)

1. Simply double-click the `start-backend.bat` file in the `s-network` directory.

### Running the Backend (Linux/Mac)

1. Navigate to the backend directory:

   ```bash
   cd s-network/backend
   ```

2. Run the server:

   ```bash
   go run server.go
   ```

3. The server will start on http://localhost:8080

### Running the Frontend (Windows)

1. Simply double-click the `start-frontend.bat` file in the `s-network` directory.

### Running the Frontend (Linux/Mac)

1. Navigate to the frontend directory:

   ```bash
   cd s-network
   ```

2. Install dependencies (if you haven't already):

   ```bash
   npm install
   ```

3. Run the development server:

   ```bash
   npm run dev
   ```

4. The frontend will start on http://localhost:3000

## Using the Chat Feature

### Standard Chat

1. Register or log in to your account
2. Navigate to the Chats page
3. You'll see a list of users you can chat with
4. Click on a user to start a private conversation
5. Type your message and press Enter or click the Send button

### Improved Chat

1. Register or log in to your account
2. Click on "Improved Chat" in the navigation bar
3. Select a user from the list on the left
4. Start chatting with enhanced features:
   - Typing indicators when the other user is typing
   - Read receipts to know when your messages have been seen
   - Real-time message delivery

## Database Information

The application uses SQLite for data storage. The database file is located at `s-network/backend/data/social-network.db`.

When you first run the application, the database will be created and populated with test users if no users exist.

### Test Users

You can log in with any of the following test users (password: "password" for all):

- Email: john@example.com
- Email: alice@example.com
- Email: bob@example.com

## Troubleshooting

- **Backend not connecting**: Make sure the backend server is running on port 8080
- **Users not showing up**: Make sure the database has been properly initialized with users
- **Database issues**: If you encounter database problems, you can delete the `backend/data/social-network.db` file and restart the backend server to recreate it
